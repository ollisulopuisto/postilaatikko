package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// version is the release tag this helper was built from (for example
// v2026.12.01.4), set with -ldflags "-X main.version=...". Development builds
// report "dev".
var version = "dev"

const maxHelperDownload = 256 << 20

var (
	latestReleaseURL = "https://api.github.com/repos/ollisulopuisto/postilaatikko/releases/latest"
	executablePath   = os.Executable
	updateHTTPClient = &http.Client{Timeout: 5 * time.Minute}
	// verifyDownloadedHelper runs the new binary once before it replaces the
	// old one, so a wrong-architecture or truncated download never goes live.
	verifyDownloadedHelper = func(ctx context.Context, path, wantVersion string) error {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		output, err := exec.CommandContext(ctx, path, "version").Output()
		if err != nil {
			return fmt.Errorf("the downloaded helper does not run on this computer: %w", err)
		}
		if got := strings.TrimSpace(string(output)); got != wantVersion {
			return fmt.Errorf("the downloaded helper reports version %q, want %q", got, wantVersion)
		}
		return nil
	}
	restartInstalledAgent = func(ctx context.Context) (bool, error) {
		status, err := getAgentStatus(ctx)
		if err != nil || !status.Installed {
			return false, err
		}
		if status.Running {
			if err := stopAgent(ctx); err != nil {
				return false, err
			}
		}
		return true, startAgent(ctx)
	}
)

type githubRelease struct {
	TagName string `json:"tag_name"`
	Assets  []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

func helperAssetName() string {
	name := "postilaatikko-helper-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

// compareVersions compares CalVer tags such as v2026.12.01.4 numerically.
// It reports ok=false when either is not a release version.
func compareVersions(a, b string) (int, bool) {
	parse := func(text string) ([]int, bool) {
		parts := strings.Split(strings.TrimPrefix(text, "v"), ".")
		if len(parts) < 3 {
			return nil, false
		}
		numbers := make([]int, len(parts))
		for i, part := range parts {
			n, err := strconv.Atoi(part)
			if err != nil || n < 0 {
				return nil, false
			}
			numbers[i] = n
		}
		return numbers, true
	}
	left, okLeft := parse(a)
	right, okRight := parse(b)
	if !okLeft || !okRight {
		return 0, false
	}
	for i := 0; i < max(len(left), len(right)); i++ {
		var l, r int
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		if l != r {
			if l < r {
				return -1, true
			}
			return 1, true
		}
	}
	return 0, true
}

func runUpdate(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("update", flag.ContinueOnError)
	check := flags.Bool("check", false, "only report whether an update is available")
	force := flags.Bool("force", false, "install even when not newer, or over a development build")
	restart := flags.Bool("restart", true, "restart the installed background service after updating")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	if runtime.GOOS == "darwin" {
		return errors.New("on macOS the helper is part of Postilaatikko.app; update the app instead")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	return updateHelper(ctx, *check, *force, *restart, out)
}

func updateHelper(ctx context.Context, check, force, restart bool, out io.Writer) error {
	release, err := fetchLatestRelease(ctx)
	if err != nil {
		return err
	}
	comparison, comparable := compareVersions(version, release.TagName)
	fmt.Fprintf(out, "Installed: %s. Latest release: %s.\n", version, release.TagName)
	if !force {
		if !comparable {
			return fmt.Errorf("cannot compare %q with %q; this is probably a development build. Pass --force to replace it", version, release.TagName)
		}
		if comparison >= 0 {
			fmt.Fprintln(out, "Already up to date.")
			return nil
		}
	}
	if check {
		fmt.Fprintln(out, "An update is available. Run `postilaatikko-helper update` to install it.")
		return nil
	}
	assetURL, sumsURL := "", ""
	for _, asset := range release.Assets {
		switch asset.Name {
		case helperAssetName():
			assetURL = asset.URL
		case "SHA256SUMS":
			sumsURL = asset.URL
		}
	}
	if assetURL == "" || sumsURL == "" {
		return fmt.Errorf("release %s has no %s with SHA256SUMS", release.TagName, helperAssetName())
	}
	want, err := fetchChecksum(ctx, sumsURL, helperAssetName())
	if err != nil {
		return err
	}
	current, err := executablePath()
	if err != nil {
		return err
	}
	if current, err = filepath.EvalSymlinks(current); err != nil {
		return err
	}
	temp, err := downloadVerified(ctx, assetURL, filepath.Dir(current), want)
	if err != nil {
		return err
	}
	defer os.Remove(temp)
	if err := verifyDownloadedHelper(ctx, temp, release.TagName); err != nil {
		return err
	}
	if err := os.Rename(temp, current); err != nil {
		return fmt.Errorf("replace %s: %w", current, err)
	}
	fmt.Fprintf(out, "Updated %s to %s.\n", current, release.TagName)
	if !restart {
		return nil
	}
	restarted, err := restartInstalledAgent(ctx)
	if err != nil {
		return fmt.Errorf("updated, but restarting the background service failed: %w", err)
	}
	if restarted {
		fmt.Fprintln(out, "Restarted the background service.")
	}
	return nil
}

func fetchLatestRelease(ctx context.Context) (*githubRelease, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, latestReleaseURL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "postilaatikko-helper/"+version)
	response, err := updateHTTPClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("check for updates: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("check for updates: GitHub answered %s", response.Status)
	}
	var release githubRelease
	if err := json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(&release); err != nil || release.TagName == "" {
		return nil, errors.New("check for updates: unreadable release information")
	}
	return &release, nil
}

func fetchChecksum(ctx context.Context, url, name string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	response, err := updateHTTPClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("download checksums: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download checksums: %s", response.Status)
	}
	scanner := bufio.NewScanner(io.LimitReader(response.Body, 1<<20))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == name {
			sum, err := hex.DecodeString(fields[0])
			if err != nil || len(sum) != sha256.Size {
				break
			}
			return sum, nil
		}
	}
	return nil, fmt.Errorf("SHA256SUMS has no valid entry for %s", name)
}

func downloadVerified(ctx context.Context, url, directory string, want []byte) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	response, err := updateHTTPClient.Do(request)
	if err != nil {
		return "", fmt.Errorf("download helper: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download helper: %s", response.Status)
	}
	file, err := os.CreateTemp(directory, ".postilaatikko-helper-update-*")
	if err != nil {
		return "", fmt.Errorf("the helper's directory must be writable to update in place: %w", err)
	}
	path := file.Name()
	hash := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(file, hash), io.LimitReader(response.Body, maxHelperDownload+1))
	closeErr := file.Close()
	fail := func(err error) (string, error) {
		_ = os.Remove(path)
		return "", err
	}
	if copyErr != nil || closeErr != nil {
		return fail(fmt.Errorf("download helper: %w", errors.Join(copyErr, closeErr)))
	}
	if written > maxHelperDownload {
		return fail(errors.New("download helper: file is unexpectedly large"))
	}
	if got := hash.Sum(nil); hex.EncodeToString(got) != hex.EncodeToString(want) {
		return fail(errors.New("the downloaded helper does not match SHA256SUMS; nothing was changed"))
	}
	if err := os.Chmod(path, 0o755); err != nil {
		return fail(err)
	}
	return path, nil
}
