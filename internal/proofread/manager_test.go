package proofread

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// The test binary doubles as a fake Punakynä: with POSTI_FAKE_PUNAKYNA set it
// behaves like `punakyna --serve --port 0 --token-stdin --exit-with-parent`.
func TestMain(m *testing.M) {
	if mode := os.Getenv("POSTI_FAKE_PUNAKYNA"); mode != "" {
		runFakePunakyna(mode)
		return
	}
	os.Exit(m.Run())
}

func runFakePunakyna(mode string) {
	in := bufio.NewReader(os.Stdin)
	token, _ := in.ReadString('\n')
	token = strings.TrimSpace(token)
	if mode == "no-ready" {
		fmt.Fprintln(os.Stderr, "libvoikko could not be loaded")
		os.Exit(3)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		os.Exit(2)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/check", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var body struct {
			Text string `json:"text"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		start := strings.Index(body.Text, "virhe virhe")
		suggestions := []Suggestion{}
		if start >= 0 {
			suggestions = append(suggestions, Suggestion{Rule: "DOUBLE_WORD", Category: "grammar", Severity: "warning", Start: start, End: start + 11, Message: "Sana toistuu", Replacements: []string{"virhe"}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"suggestions": suggestions})
	})
	go func() { _ = http.Serve(ln, mux) }()
	fmt.Printf("{\"punakyna\": \"ready\", \"port\": %d}\n", ln.Addr().(*net.TCPAddr).Port)
	// --exit-with-parent: leave when stdin closes.
	for {
		if _, err := in.ReadString('\n'); err != nil {
			os.Exit(0)
		}
	}
}

func fakeManager(t *testing.T, mode string, idle time.Duration) *Manager {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	m := NewManager(Options{
		Find:    func() (string, error) { return exe, nil },
		Env:     []string{"POSTI_FAKE_PUNAKYNA=" + mode},
		IdleFor: idle,
	})
	t.Cleanup(m.Stop)
	return m
}

func TestCheckStartsOnDemandAndReturnsSuggestions(t *testing.T) {
	m := fakeManager(t, "ok", time.Minute)
	if m.Status().Running {
		t.Fatal("must not start before the first check")
	}
	got, err := m.Check(context.Background(), "Tämä on virhe virhe.")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Rule != "DOUBLE_WORD" || got[0].Category != "grammar" || got[0].Replacements[0] != "virhe" {
		t.Fatalf("suggestions = %+v", got)
	}
	if !m.Status().Running {
		t.Fatal("running after a check")
	}
}

func TestStopsWhenIdle(t *testing.T) {
	m := fakeManager(t, "ok", 150*time.Millisecond)
	if _, err := m.Check(context.Background(), "teksti"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for m.Status().Running && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if m.Status().Running {
		t.Fatal("still running after the idle period")
	}
	// The next check starts it again.
	if _, err := m.Check(context.Background(), "teksti"); err != nil {
		t.Fatal(err)
	}
}

func TestStartFailureIsReportedWithItsOutput(t *testing.T) {
	m := fakeManager(t, "no-ready", time.Minute)
	_, err := m.Check(context.Background(), "teksti")
	if err == nil || !strings.Contains(err.Error(), "libvoikko") {
		t.Fatalf("err = %v, want the process's own message", err)
	}
	if st := m.Status(); st.Running || !strings.Contains(st.Error, "libvoikko") {
		t.Fatalf("status = %+v", st)
	}
}

func TestNotInstalled(t *testing.T) {
	m := NewManager(Options{Find: func() (string, error) { return "", ErrNotInstalled }})
	if _, err := m.Check(context.Background(), "teksti"); err != ErrNotInstalled {
		t.Fatalf("err = %v", err)
	}
	if st := m.Status(); st.Installed {
		t.Fatalf("status = %+v", st)
	}
}

// Against the real Punakynä, when PUNAKYNA_BIN points at it (opt-in: needs
// Python and libvoikko). Positions are code points; "virhe virhe" repeats.
func TestRealPunakyna(t *testing.T) {
	bin := os.Getenv("PUNAKYNA_BIN")
	if bin == "" || os.Getenv("POSTI_FAKE_PUNAKYNA") != "" {
		t.Skip("PUNAKYNA_BIN not set")
	}
	m := NewManager(Options{Find: func() (string, error) { return bin, nil }, Args: []string{"--prefer-active", "--max-sentence-words", "25"}, IdleFor: time.Minute})
	t.Cleanup(m.Stop)
	got, err := m.Check(context.Background(), "Hyvää päivää. Tämä on virhe virhe. Kirjotin väärin.")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 {
		t.Fatal("no suggestions for text with a repeated word and a misspelling")
	}
	for _, s := range got {
		t.Logf("%s %s %d-%d %q %v", s.Category, s.Rule, s.Start, s.End, s.Message, s.Replacements)
	}
}
