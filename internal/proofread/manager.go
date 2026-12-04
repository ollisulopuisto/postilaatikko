// Package proofread runs Punakynä, a local Finnish proofreader, on demand.
//
// The manager starts `punakyna --serve --port 0 --token-stdin
// --exit-with-parent` on the first check, hands it a one-run token over
// stdin, reads its port from the first stdout line and stops it after an idle
// period (or when the app quits). Because Punakynä exits when its stdin
// closes, it cannot outlive the app even after a crash. Text never leaves the
// machine: the server listens on loopback only.
package proofread

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ErrNotInstalled means no `punakyna` command was found.
var ErrNotInstalled = errors.New("punakyna is not installed")

// Suggestion is one Punakynä finding. Start and End are Unicode code point
// offsets into the checked text (Python string indices).
type Suggestion struct {
	Rule         string   `json:"rule"`
	Category     string   `json:"category"` // spelling | grammar | style
	Severity     string   `json:"severity"` // error | warning | style | info
	Start        int      `json:"start"`
	End          int      `json:"end"`
	Message      string   `json:"message"`
	Replacements []string `json:"replacements"`
}

// Status describes the proofreader for Settings.
type Status struct {
	Installed bool   `json:"installed"`
	Running   bool   `json:"running"`
	Path      string `json:"path"`
	Error     string `json:"error"`
}

// Options configure a Manager. Zero values pick the defaults.
type Options struct {
	Find    func() (string, error) // locates the punakyna command
	Args    []string               // extra arguments, e.g. style advice flags
	Env     []string               // extra environment
	IdleFor time.Duration          // stop after this long without a check
}

// Manager owns at most one Punakynä process.
type Manager struct {
	opts Options

	mu       sync.Mutex
	cmd      *exec.Cmd
	stdin    io.WriteCloser
	port     int
	token    string
	lastErr  string
	path     string
	idle     *time.Timer
	starting chan struct{}
	client   *http.Client
}

// NewManager returns a Manager; nothing starts until the first Check.
func NewManager(opts Options) *Manager {
	if opts.Find == nil {
		opts.Find = FindCommand
	}
	if opts.IdleFor <= 0 {
		opts.IdleFor = 5 * time.Minute
	}
	return &Manager{opts: opts, client: &http.Client{Timeout: 20 * time.Second}}
}

// appPaths are the Punakynä.app installs tried first.
var appPaths = func() []string {
	home, _ := os.UserHomeDir()
	return []string{DefaultAppPath, filepath.Join(home, "Applications", appName)}
}()

// FindCommand looks for Punakynä.app first, then the punakyna command where
// `uv tool install` and Homebrew put it. Apps started from Finder get a
// minimal PATH, so the usual places are tried explicitly.
func FindCommand() (string, error) {
	if path := os.Getenv("PUNAKYNA_BIN"); path != "" {
		return path, nil
	}
	for _, app := range appPaths {
		launcher := filepath.Join(app, "Contents", "MacOS", "punakyna")
		if info, err := os.Stat(launcher); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return launcher, nil
		}
	}
	if path, err := exec.LookPath("punakyna"); err == nil {
		return path, nil
	}
	home, _ := os.UserHomeDir()
	for _, candidate := range []string{
		filepath.Join(home, ".local", "bin", "punakyna"),
		"/opt/homebrew/bin/punakyna",
		"/usr/local/bin/punakyna",
	} {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return candidate, nil
		}
	}
	return "", ErrNotInstalled
}

// Status reports whether Punakynä is installed and running.
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := Status{Running: m.cmd != nil && m.port > 0, Error: m.lastErr, Path: m.path}
	if st.Path == "" {
		if path, err := m.opts.Find(); err == nil {
			st.Path = path
		}
	}
	st.Installed = st.Path != ""
	return st
}

// Check proofreads text, starting Punakynä if needed.
func (m *Manager) Check(ctx context.Context, text string) ([]Suggestion, error) {
	port, token, err := m.ensureStarted(ctx)
	if err != nil {
		return nil, err
	}
	body, _ := json.Marshal(map[string]string{"text": text})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/check", port), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := m.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("punakyna check: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("punakyna check: %s: %s", resp.Status, strings.TrimSpace(string(msg)))
	}
	var out struct {
		Suggestions []Suggestion `json:"suggestions"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("punakyna check: %w", err)
	}
	m.touch()
	if out.Suggestions == nil {
		out.Suggestions = []Suggestion{}
	}
	return out.Suggestions, nil
}

// Stop ends the Punakynä process, if any.
func (m *Manager) Stop() {
	m.mu.Lock()
	cmd, stdin := m.cmd, m.stdin
	m.cmd, m.stdin, m.port, m.token = nil, nil, 0, ""
	if m.idle != nil {
		m.idle.Stop()
		m.idle = nil
	}
	m.mu.Unlock()
	stopProcess(cmd, stdin)
}

func stopProcess(cmd *exec.Cmd, stdin io.WriteCloser) {
	if cmd == nil {
		return
	}
	if stdin != nil {
		_ = stdin.Close() // --exit-with-parent: closing stdin asks it to leave
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		_ = cmd.Process.Kill()
		<-done
	}
}

func (m *Manager) touch() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.idle != nil {
		m.idle.Reset(m.opts.IdleFor)
	}
}

func (m *Manager) ensureStarted(ctx context.Context) (int, string, error) {
	for {
		m.mu.Lock()
		if m.cmd != nil && m.port > 0 {
			port, token := m.port, m.token
			m.mu.Unlock()
			return port, token, nil
		}
		if wait := m.starting; wait != nil {
			m.mu.Unlock()
			select {
			case <-wait:
				continue
			case <-ctx.Done():
				return 0, "", ctx.Err()
			}
		}
		m.starting = make(chan struct{})
		m.mu.Unlock()
		err := m.start()
		m.mu.Lock()
		close(m.starting)
		m.starting = nil
		if err != nil {
			m.lastErr = err.Error()
			m.mu.Unlock()
			return 0, "", err
		}
		m.lastErr = ""
		m.mu.Unlock()
	}
}

func (m *Manager) start() error {
	path, err := m.opts.Find()
	if err != nil {
		return err
	}
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return err
	}
	token := hex.EncodeToString(tokenBytes)
	args := append([]string{"--serve", "--port", "0", "--token-stdin", "--exit-with-parent"}, m.opts.Args...)
	cmd := exec.Command(path, args...)
	cmd.Env = append(append(os.Environ(), voikkoEnv()...), m.opts.Env...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr lockedBuffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start punakyna: %w", err)
	}
	if _, err := io.WriteString(stdin, token+"\n"); err != nil {
		stopProcess(cmd, stdin)
		return fmt.Errorf("start punakyna: %w", err)
	}
	ready := make(chan int, 1)
	go func() {
		line, err := bufio.NewReader(stdout).ReadString('\n')
		var msg struct {
			Ready string `json:"punakyna"`
			Port  int    `json:"port"`
		}
		if err == nil && json.Unmarshal([]byte(line), &msg) == nil && msg.Ready == "ready" && msg.Port > 0 {
			ready <- msg.Port
			_, _ = io.Copy(io.Discard, stdout)
			return
		}
		ready <- 0
	}()
	var port int
	select {
	case port = <-ready:
	case <-time.After(30 * time.Second):
	}
	if port == 0 {
		stopProcess(cmd, stdin)
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			detail = "no ready line"
		}
		return fmt.Errorf("punakyna did not start: %s", lastLines(detail, 4))
	}
	m.mu.Lock()
	m.cmd, m.stdin, m.port, m.token, m.path = cmd, stdin, port, token, path
	m.idle = time.AfterFunc(m.opts.IdleFor, m.Stop)
	m.mu.Unlock()
	return nil
}

// voikkoEnv points Punakynä at Homebrew's libvoikko when the caller has not.
func voikkoEnv() []string {
	var env []string
	if os.Getenv("PUNAKYNA_LIBVOIKKO_PATH") == "" {
		for _, dir := range []string{"/opt/homebrew/lib", "/usr/local/lib"} {
			if _, err := os.Stat(filepath.Join(dir, "libvoikko.1.dylib")); err == nil {
				env = append(env, "PUNAKYNA_LIBVOIKKO_PATH="+dir)
				break
			}
		}
	}
	if os.Getenv("PUNAKYNA_VOIKKO_DICTIONARY_PATH") == "" {
		for _, dir := range []string{"/opt/homebrew/lib/voikko", "/usr/local/lib/voikko"} {
			if _, err := os.Stat(dir); err == nil {
				env = append(env, "PUNAKYNA_VOIKKO_DICTIONARY_PATH="+dir)
				break
			}
		}
	}
	return env
}

func lastLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, " / ")
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.buf.Len() > 16<<10 {
		return len(p), nil
	}
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
