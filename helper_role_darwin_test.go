package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/app"
)

const runMainEnv = "POSTI_TEST_RUN_MAIN"

// TestMain lets this test program stand in for the app program.
func TestMain(m *testing.M) {
	if os.Getenv(runMainEnv) != "" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// bundle returns the two programs of an app that the user has renamed: this
// test program under the app's file name, and the launcher as the Makefile
// compiles it.
func bundle(t *testing.T) (appProgram, launcher string) {
	t.Helper()
	folder, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	folder = filepath.Join(folder, "Oma & vanha pösti 2.app", "Contents", "MacOS")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("wails.json")
	if err != nil {
		t.Fatal(err)
	}
	var project struct {
		OutputFilename string `json:"outputfilename"`
	}
	if err := json.Unmarshal(raw, &project); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	appProgram = filepath.Join(folder, project.OutputFilename)
	if os.Link(self, appProgram) != nil { // another disk
		if out, err := exec.Command("cp", self, appProgram).CombinedOutput(); err != nil {
			t.Fatalf("copy the app program: %v\n%s", err, out)
		}
	}
	launcher = filepath.Join(folder, "postilaatikko-helper")
	compile := exec.Command("make", "--no-print-directory", "helper-launcher", "GOARCH="+runtime.GOARCH, "HELPER_LAUNCHER="+launcher)
	if out, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("compile the launcher: %v\n%s", err, out)
	}
	return appProgram, launcher
}

// start runs a program that never sees the user's own data: HOME is a folder
// that does not exist, and must not exist afterwards either.
func start(t *testing.T, program string, args ...string) (stdout, stderr string, status int) {
	t.Helper()
	home := filepath.Join(t.TempDir(), "home")
	args = slices.Clone(args)
	for i := range args {
		args[i] = strings.ReplaceAll(args[i], "HOME", home)
	}
	command := exec.Command(program, args...)
	command.Env = append(os.Environ(), runMainEnv+"=1", "HOME="+home, "XDG_DATA_HOME=", "XDG_CONFIG_HOME=")
	var out, errors bytes.Buffer
	command.Stdout, command.Stderr = &out, &errors
	_ = command.Run()
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Errorf("%s %v wrote to the home folder", filepath.Base(program), args)
	}
	return strings.ReplaceAll(out.String(), home, "HOME"), strings.ReplaceAll(errors.String(), home, "HOME"), command.ProcessState.ExitCode()
}

// mustBeTheHelper stops the test before it could open the app's window: both
// programs know --version, and only the helper's answer has the v.
func mustBeTheHelper(t *testing.T, program string) {
	t.Helper()
	if out, errors, _ := start(t, program, "--version"); strings.TrimSpace(out) != "v"+app.Version {
		t.Fatalf("%s did not start the helper: --version = %q %q", program, out, errors)
	}
}

// The bundled helper and the standalone one are the same program to a user:
// same version, same commands, same flags, same errors.
func TestBundledHelperAnswersLikeTheStandaloneHelper(t *testing.T) {
	_, launcher := bundle(t)
	mustBeTheHelper(t, launcher)
	standalone := filepath.Join(t.TempDir(), "postilaatikko-helper")
	if out, err := exec.Command("go", "build", "-ldflags", "-X main.version=v"+app.Version, "-o", standalone, "./cmd/postilaatikko-helper").CombinedOutput(); err != nil {
		t.Fatalf("build the standalone helper: %v\n%s", err, out)
	}
	// What a login item from before the launcher contains. Without a mail
	// database the helper stops before it looks for its key.
	oldLoginItem := []string{"serve", "--identity", "studio", "--data", "HOME/data", "--queue", "HOME/data/send-later-helper",
		"--listen", "127.0.0.1:0", "--api-listen", "127.0.0.1:0", "--sync"}
	for _, args := range [][]string{
		{}, {"version"}, {"no-such-command", "--no-such-flag"}, {"serve", "--help"}, {"install-agent", "--help"},
		{"bootstrap", "--help"}, {"update", "--help"}, {"update"}, {"auto-update"}, {"setup", "--help"},
		{"pair-code", "--help"}, {"repair-summaries", "--help"}, {"api-client"}, {"serve", "stray"}, oldLoginItem,
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			wantOut, wantErr, wantStatus := start(t, standalone, args...)
			out, errors, status := start(t, launcher, args...)
			if out != wantOut || errors != wantErr || status != wantStatus {
				t.Errorf("bundled: %d %q %q\nstandalone: %d %q %q", status, out, errors, wantStatus, wantOut, wantErr)
			}
		})
	}
	if _, errors, status := start(t, launcher, "update"); status != 1 || !strings.Contains(errors, "update the app instead") {
		t.Errorf("update: status %d, %q", status, errors)
	}
}

// macOS opens files and mail links in the app with events, and older ways give
// them as arguments. Only the name that a program was started under counts.
func TestTheAppItselfIsNeverTheHelper(t *testing.T) {
	appProgram, _ := bundle(t)
	link := filepath.Join(t.TempDir(), "posti")
	if err := os.Symlink(appProgram, link); err != nil {
		t.Fatal(err)
	}
	for _, program := range []string{appProgram, link} {
		for _, args := range [][]string{{}, {"mailto:postilaatikko-helper"}, {"/tmp/postilaatikko-helper"}, {"postilaatikko-helper"}} {
			// --version: the app answers and stops before it opens a window.
			out, errors, status := start(t, program, append([]string{"--version"}, args...)...)
			if strings.TrimSpace(out) != app.Version || status != 0 {
				t.Errorf("%s %v: status %d, %q %q", program, args, status, out, errors)
			}
		}
	}
}

// Many ways lead to the launcher: a link in the user's PATH, or a path typed
// in other letters, which the file system accepts.
func TestLauncherStartsTheHelperHoweverItIsNamed(t *testing.T) {
	_, launcher := bundle(t)
	link := filepath.Join(t.TempDir(), "helper")
	if err := os.Symlink(launcher, link); err != nil {
		t.Fatal(err)
	}
	mustBeTheHelper(t, link)
	otherLetters := filepath.Join(filepath.Dir(launcher), "Postilaatikko-Helper")
	if _, err := os.Stat(otherLetters); err != nil {
		t.Skip("this disk tells the two names apart")
	}
	mustBeTheHelper(t, otherLetters)
}

func TestLauncherSaysWhenTheAppIsMissing(t *testing.T) {
	appProgram, launcher := bundle(t)
	if err := os.Remove(appProgram); err != nil {
		t.Fatal(err)
	}
	_, errors, status := start(t, launcher, "version")
	if status != 1 || !strings.Contains(errors, "cannot start the Postilaatikko app") || !strings.Contains(errors, appProgram) {
		t.Fatalf("status %d: %q", status, errors)
	}
}
