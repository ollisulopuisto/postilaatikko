package proofread

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// TeamID is the Apple Developer team that signs Punakynä.app. The updater
// installs nothing signed by anyone else.
const TeamID = "LWSR8T5392"

const (
	appName     = "Punakynä.app"
	githubAPI   = "https://api.github.com"
	releasePath = "/repos/ollisulopuisto/punakyna/releases/latest"
)

// DefaultAppPath is where Punakynä.app is installed and updated.
const DefaultAppPath = "/Applications/" + appName

// UpdateResult says what Update did.
type UpdateResult struct {
	Updated  bool   `json:"updated"`
	Version  string `json:"version"`  // latest release
	Previous string `json:"previous"` // installed before; "" when it was a first install
}

// Updater installs or updates Punakynä.app from its GitHub releases. A
// release is installed only when its DMG matches the release checksum, the
// app inside is signed by TeamID, Gatekeeper accepts it (notarized) and its
// version is the release's.
type Updater struct {
	AppPath  string
	API      string // GitHub API base, for tests
	Client   *http.Client
	Run      func(ctx context.Context, name string, args ...string) (string, error)
	MountDir func() (string, error)
}

// NewUpdater returns an Updater for DefaultAppPath.
func NewUpdater() *Updater {
	return &Updater{
		AppPath: DefaultAppPath,
		API:     githubAPI,
		Client:  &http.Client{Timeout: 5 * time.Minute},
		Run: func(ctx context.Context, name string, args ...string) (string, error) {
			out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
			return string(out), err
		},
		MountDir: func() (string, error) { return os.MkdirTemp("", "punakyna-dmg-") },
	}
}

type release struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

// ErrNoRelease means Punakynä.app has no published release yet.
var ErrNoRelease = errors.New("punakyna: no release published yet")

// Latest returns the newest released version and its DMG and checksum URLs.
func (u *Updater) latest(ctx context.Context) (version, dmgName, dmgURL, sumsURL string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.API+releasePath, nil)
	if err != nil {
		return "", "", "", "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := u.Client.Do(req)
	if err != nil {
		return "", "", "", "", fmt.Errorf("punakyna release: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return "", "", "", "", ErrNoRelease
	}
	if resp.StatusCode != http.StatusOK {
		return "", "", "", "", fmt.Errorf("punakyna release: %s", resp.Status)
	}
	var rel release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
		return "", "", "", "", fmt.Errorf("punakyna release: %w", err)
	}
	version = strings.TrimPrefix(rel.Tag, "v")
	for _, asset := range rel.Assets {
		switch {
		case strings.HasSuffix(asset.Name, "-macos-arm64.dmg"):
			dmgName, dmgURL = asset.Name, asset.URL
		case asset.Name == "SHA256.txt":
			sumsURL = asset.URL
		}
	}
	if version == "" || dmgURL == "" || sumsURL == "" {
		return "", "", "", "", errors.New("punakyna release has no macOS DMG and checksums")
	}
	return version, dmgName, dmgURL, sumsURL, nil
}

// LatestVersion reports the newest released version.
func (u *Updater) LatestVersion(ctx context.Context) (string, error) {
	version, _, _, _, err := u.latest(ctx)
	return version, err
}

// Update installs the latest release when it is newer than the installed
// app (or when none is installed). The caller stops Punakynä first.
func (u *Updater) Update(ctx context.Context) (UpdateResult, error) {
	version, dmgName, dmgURL, sumsURL, err := u.latest(ctx)
	if err != nil {
		return UpdateResult{}, err
	}
	installed, _ := InstalledVersion(u.AppPath)
	result := UpdateResult{Version: version, Previous: installed}
	if installed != "" && !newerVersion(version, installed) {
		return result, nil
	}

	sums, err := u.download(ctx, sumsURL, 1<<16)
	if err != nil {
		return result, err
	}
	want := checksumFor(string(sums), dmgName)
	if want == "" {
		return result, fmt.Errorf("punakyna release: no checksum for %s", dmgName)
	}
	dmg, err := os.CreateTemp("", "punakyna-*.dmg")
	if err != nil {
		return result, err
	}
	defer os.Remove(dmg.Name())
	if err := u.downloadTo(ctx, dmgURL, dmg); err != nil {
		dmg.Close()
		return result, err
	}
	dmg.Close()
	if got, err := fileSHA256(dmg.Name()); err != nil || got != want {
		return result, fmt.Errorf("punakyna DMG checksum does not match the release (%s)", got)
	}

	mount, err := u.MountDir()
	if err != nil {
		return result, err
	}
	if _, err := u.Run(ctx, "hdiutil", "attach", "-nobrowse", "-readonly", "-noautoopen", "-mountpoint", mount, dmg.Name()); err != nil {
		return result, fmt.Errorf("open punakyna DMG: %w", err)
	}
	defer func() { _, _ = u.Run(context.Background(), "hdiutil", "detach", mount, "-quiet") }()

	source := filepath.Join(mount, appName)
	if err := u.verifyApp(ctx, source, version); err != nil {
		return result, err
	}
	if err := u.install(ctx, source); err != nil {
		return result, err
	}
	result.Updated = true
	return result, nil
}

// verifyApp checks the team, the signature, Gatekeeper (notarization) and the version.
func (u *Updater) verifyApp(ctx context.Context, app, version string) error {
	info, err := u.Run(ctx, "codesign", "-dv", "--verbose=2", app)
	if err != nil {
		return fmt.Errorf("punakyna app signature: %w", err)
	}
	if team := field(info, "TeamIdentifier"); team != TeamID {
		return fmt.Errorf("punakyna app is signed by team %q, not %s", team, TeamID)
	}
	if out, err := u.Run(ctx, "codesign", "--verify", "--deep", "--strict", app); err != nil {
		return fmt.Errorf("punakyna app signature is not intact: %s", strings.TrimSpace(out))
	}
	if out, err := u.Run(ctx, "spctl", "--assess", "--type", "execute", "--verbose", app); err != nil {
		return fmt.Errorf("Gatekeeper rejects the punakyna app (not notarized?): %s", strings.TrimSpace(out))
	}
	got, err := InstalledVersion(app)
	if err != nil || got != version {
		return fmt.Errorf("punakyna app version %q does not match the release %s", got, version)
	}
	return nil
}

// install copies the app beside the current one, then swaps it in, so a
// failure leaves the installed app untouched.
func (u *Updater) install(ctx context.Context, source string) error {
	dir := filepath.Dir(u.AppPath)
	suffix := randomSuffix()
	staging := filepath.Join(dir, "."+appName+".new-"+suffix)
	if out, err := u.Run(ctx, "ditto", source, staging); err != nil {
		_ = os.RemoveAll(staging)
		return fmt.Errorf("copy punakyna app to %s: %s %w", dir, strings.TrimSpace(out), err)
	}
	old := filepath.Join(dir, "."+appName+".old-"+suffix)
	hadOld := false
	if _, err := os.Stat(u.AppPath); err == nil {
		if err := os.Rename(u.AppPath, old); err != nil {
			_ = os.RemoveAll(staging)
			return fmt.Errorf("replace punakyna app: %w", err)
		}
		hadOld = true
	}
	if err := os.Rename(staging, u.AppPath); err != nil {
		if hadOld {
			_ = os.Rename(old, u.AppPath)
		}
		_ = os.RemoveAll(staging)
		return fmt.Errorf("replace punakyna app: %w", err)
	}
	if hadOld {
		_ = os.RemoveAll(old)
	}
	return nil
}

func (u *Updater) download(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := u.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

func (u *Updater) downloadTo(ctx context.Context, url string, dst io.Writer) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := u.Client.Do(req)
	if err != nil {
		return fmt.Errorf("download punakyna DMG: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download punakyna DMG: %s", resp.Status)
	}
	_, err = io.Copy(dst, io.LimitReader(resp.Body, 1<<30))
	return err
}

// InstalledVersion reads CFBundleShortVersionString from an app's Info.plist.
func InstalledVersion(app string) (string, error) {
	data, err := os.ReadFile(filepath.Join(app, "Contents", "Info.plist"))
	if err != nil {
		return "", err
	}
	decoder := xml.NewDecoder(strings.NewReader(string(data)))
	var lastKey string
	var inKey, inString bool
	for {
		token, err := decoder.Token()
		if err != nil {
			return "", errors.New("no CFBundleShortVersionString")
		}
		switch t := token.(type) {
		case xml.StartElement:
			inKey, inString = t.Name.Local == "key", t.Name.Local == "string"
		case xml.EndElement:
			inKey, inString = false, false
		case xml.CharData:
			if inKey {
				lastKey = string(t)
			} else if inString && lastKey == "CFBundleShortVersionString" {
				return strings.TrimSpace(string(t)), nil
			}
		}
	}
}

// newerVersion reports whether dotted version a is newer than b.
func newerVersion(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}

func checksumFor(sums, name string) string {
	scanner := bufio.NewScanner(strings.NewReader(sums))
	for scanner.Scan() {
		parts := strings.Fields(scanner.Text())
		if len(parts) == 2 && strings.TrimPrefix(parts[1], "*") == name && len(parts[0]) == 64 {
			return strings.ToLower(parts[0])
		}
	}
	return ""
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func field(text, key string) string {
	for _, line := range strings.Split(text, "\n") {
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), key+"="); ok {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func randomSuffix() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
