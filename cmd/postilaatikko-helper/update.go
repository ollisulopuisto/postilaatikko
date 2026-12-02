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

// provenanceAssetName is the Sigstore bundle of the edge build's GitHub
// artifact attestation.
const provenanceAssetName = "provenance.sigstore.json"

// downloadBundle saves the provenance bundle (at most 4 MiB) next to the
// helper and returns its path.
func downloadBundle(ctx context.Context, url, directory string) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	response, err := updateHTTPClient.Do(request)
	if err != nil {
		return "", fmt.Errorf("download build provenance: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download build provenance: %s", response.Status)
	}
	file, err := os.CreateTemp(directory, ".postilaatikko-helper-provenance-*.json")
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(file, io.LimitReader(response.Body, 4<<20)); err != nil {
		file.Close()
		os.Remove(file.Name())
		return "", err
	}
	if err := file.Close(); err != nil {
		os.Remove(file.Name())
		return "", err
	}
	return file.Name(), nil
}

var (
	latestReleaseURL = "https://api.github.com/repos/ollisulopuisto/postilaatikko/releases/latest"
	// edgeReleaseURL is the rolling pre-release CI rebuilds from every push to
	// main (helper-edge.yml). Its name carries the build's version.
	edgeReleaseURL = "https://api.github.com/repos/ollisulopuisto/postilaatikko/releases/tags/helper-edge"
	// verifyProvenance checks that binary was built by this repository's
	// helper-edge workflow from main, using the Sigstore bundle CI published
	// next to it. It needs the GitHub CLI and fails closed without it.
	verifyProvenance = func(ctx context.Context, binary, bundle string) error {
		gh, err := exec.LookPath("gh")
		if err != nil {
			return errors.New("the GitHub CLI (gh) is required to verify edge builds; install it (apt install gh)")
		}
		ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		output, err := exec.CommandContext(ctx, gh, "attestation", "verify", binary,
			"--bundle", bundle,
			"--repo", "ollisulopuisto/postilaatikko",
			"--signer-workflow", "ollisulopuisto/postilaatikko/.github/workflows/helper-edge.yml",
			"--source-ref", "refs/heads/main",
			"--deny-self-hosted-runners",
		).CombinedOutput()
		if err != nil {
			return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(output)))
		}
		return nil
	}
	// helperServiceHealthy reports whether the restarted service stayed up.
	helperServiceHealthy = func(ctx context.Context) (bool, error) {
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(20 * time.Second):
		}
		status, err := getAgentStatus(ctx)
		return status.Running, err
	}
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
	Name    string `json:"name"`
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
	channel := flags.String("channel", "stable", "stable (published releases) or edge (every build of main)")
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
	if *channel != "stable" && *channel != "edge" {
		return fmt.Errorf("unknown channel %q (stable or edge)", *channel)
	}
	return updateHelper(ctx, *channel, *check, *force, *restart, out)
}

// runAutoUpdate turns automatic updates on (a systemd user timer on Linux)
// for a channel, or off.
func runAutoUpdate(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("auto-update", flag.ContinueOnError)
	channel := flags.String("channel", "stable", "stable (daily) or edge (every build of main, checked every 15 minutes)")
	off := flags.Bool("off", false, "turn automatic updates off")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if runtime.GOOS != "linux" {
		return errors.New("automatic helper updates use a systemd timer and are available on Linux only")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if *off {
		if err := removeUpdateTimer(ctx); err != nil {
			return err
		}
		fmt.Fprintln(out, "Automatic helper updates are off.")
		return nil
	}
	if *channel != "stable" && *channel != "edge" {
		return fmt.Errorf("unknown channel %q (stable or edge)", *channel)
	}
	if err := installUpdateTimer(ctx, *channel); err != nil {
		return err
	}
	fmt.Fprintf(out, "Automatic helper updates are on (%s channel).\n", *channel)
	return nil
}

func updateHelper(ctx context.Context, channel string, check, force, restart bool, out io.Writer) error {
	url := latestReleaseURL
	if channel == "edge" {
		url = edgeReleaseURL
	}
	release, err := fetchRelease(ctx, url)
	if err != nil {
		return err
	}
	target := release.TagName
	if channel == "edge" {
		target = release.Name
	}
	comparison, comparable := compareVersions(version, target)
	fmt.Fprintf(out, "Installed: %s. Latest %s build: %s.\n", version, channel, target)
	if !force {
		if !comparable {
			return fmt.Errorf("cannot compare %q with %q; this is probably a development build. Pass --force to replace it", version, target)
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
	assetURL, sumsURL, provenanceURL := "", "", ""
	for _, asset := range release.Assets {
		switch asset.Name {
		case helperAssetName():
			assetURL = asset.URL
		case "SHA256SUMS":
			sumsURL = asset.URL
		case provenanceAssetName:
			provenanceURL = asset.URL
		}
	}
	if channel == "edge" && provenanceURL == "" {
		return fmt.Errorf("edge build %s has no %s; refusing to install it without build provenance", target, provenanceAssetName)
	}
	if assetURL == "" || sumsURL == "" {
		return fmt.Errorf("release %s has no %s with SHA256SUMS", target, helperAssetName())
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
	if channel == "edge" {
		bundle, err := downloadBundle(ctx, provenanceURL, filepath.Dir(current))
		if err != nil {
			return err
		}
		defer os.Remove(bundle)
		if err := verifyProvenance(ctx, temp, bundle); err != nil {
			return fmt.Errorf("edge build %s failed build provenance verification; not installed: %w", target, err)
		}
		fmt.Fprintln(out, "Build provenance verified: built by helper-edge.yml from main.")
	}
	if err := verifyDownloadedHelper(ctx, temp, target); err != nil {
		return err
	}
	// Keep the running binary as .prev: the rollback if the new one does not
	// come up, and by hand otherwise.
	previous := current + ".prev"
	if err := os.Rename(current, previous); err != nil {
		return fmt.Errorf("keep previous helper: %w", err)
	}
	if err := os.Rename(temp, current); err != nil {
		_ = os.Rename(previous, current)
		return fmt.Errorf("replace %s: %w", current, err)
	}
	fmt.Fprintf(out, "Updated %s to %s (previous kept as %s).\n", current, target, previous)
	if !restart {
		return nil
	}
	restarted, err := restartInstalledAgent(ctx)
	healthy := err == nil
	if err == nil && restarted {
		healthy, err = helperServiceHealthy(ctx)
		healthy = healthy && err == nil
	}
	if !healthy {
		if rollbackErr := os.Rename(previous, current); rollbackErr != nil {
			return fmt.Errorf("new helper did not come back (%v) and restoring %s failed: %w", err, previous, rollbackErr)
		}
		if _, restartErr := restartInstalledAgent(ctx); restartErr != nil {
			return fmt.Errorf("new helper did not come back (%v); previous binary restored but restart failed: %w", err, restartErr)
		}
		return fmt.Errorf("new helper %s did not come back (%v); rolled back to the previous binary", target, err)
	}
	if restarted {
		fmt.Fprintln(out, "Restarted the background service.")
	}
	return nil
}

func fetchRelease(ctx context.Context, url string) (*githubRelease, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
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
