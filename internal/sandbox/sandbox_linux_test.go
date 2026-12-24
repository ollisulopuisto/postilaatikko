//go:build linux

package sandbox

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

// The lock cannot be undone, so every check runs in a child process: this
// test binary started again with the check's name.
func TestMain(m *testing.M) {
	if check := os.Getenv("SANDBOX_CHECK"); check != "" {
		if err := checks[check](os.Getenv("SANDBOX_DIR")); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func runCheck(t *testing.T, name string) {
	t.Helper()
	runCheckWith(t, os.Args[0], name)
}

func runCheckWith(t *testing.T, program, name string) {
	t.Helper()
	abi, _, errno := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, 0, 0, unix.LANDLOCK_CREATE_RULESET_VERSION)
	if errno != 0 || abi < 1 {
		if os.Getenv("CI") != "" {
			t.Fatalf("CI must test the lock, but Landlock is unavailable: %v", errno)
		}
		t.Skip("this kernel has no Landlock")
	}
	dir := t.TempDir()
	for _, sub := range []string{"data", "certs", "home"} {
		if err := os.Mkdir(filepath.Join(dir, sub), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, sub, "file"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	command := exec.Command(program)
	// TMPDIR must not open up the directory the checks try to reach.
	command.Env = append(os.Environ(), "SANDBOX_CHECK="+name, "SANDBOX_DIR="+dir)
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

func options(dir string) Options {
	return Options{
		Writable:  []string{filepath.Join(dir, "data"), filepath.Join(dir, "missing")},
		Readable:  []string{filepath.Join(dir, "certs", "file"), ""},
		noTempDir: true,
	}
}

func lock(o Options) error {
	status, err := Lock(o)
	if err != nil {
		return err
	}
	if !status.Files || !status.Calls {
		return fmt.Errorf("lock is not complete: %+v", status)
	}
	return nil
}

func refused(what string, err error, want ...error) error {
	for _, w := range want {
		if errors.Is(err, w) {
			return nil
		}
	}
	return fmt.Errorf("%s: want it refused with %v, got %v", what, want, err)
}

var checks = map[string]func(string) error{
	"files": func(dir string) error {
		if err := lock(options(dir)); err != nil {
			return err
		}
		data := filepath.Join(dir, "data")
		for step, err := range map[string]error{
			"write":  os.WriteFile(filepath.Join(data, "new"), []byte("x"), 0o600),
			"rename": os.Rename(filepath.Join(data, "file"), filepath.Join(data, "other")),
			"mkdir":  os.Mkdir(filepath.Join(data, "sub"), 0o700),
			"grow":   os.Truncate(filepath.Join(data, "new"), 100),
			"null":   os.WriteFile("/dev/null", []byte("x"), 0),
		} {
			if err != nil {
				return fmt.Errorf("own data, %s: %w", step, err)
			}
		}
		if _, err := os.ReadFile(filepath.Join(dir, "certs", "file")); err != nil {
			return fmt.Errorf("certificate: %w", err)
		}
		if _, err := os.ReadDir("/etc/ssl"); err != nil {
			return fmt.Errorf("list certificates: %w", err)
		}
		if _, err := os.ReadFile("/etc/hosts"); err != nil {
			return fmt.Errorf("system configuration: %w", err)
		}
		if err := refused("write a certificate", os.WriteFile(filepath.Join(dir, "certs", "file"), nil, 0o600), os.ErrPermission); err != nil {
			return err
		}
		_, err := os.ReadFile(filepath.Join(dir, "home", "file"))
		if err := refused("read elsewhere", err, os.ErrPermission); err != nil {
			return err
		}
		if err := refused("write elsewhere", os.WriteFile(filepath.Join(dir, "home", "new"), nil, 0o600), os.ErrPermission); err != nil {
			return err
		}
		return refused("run a program", exec.Command("/bin/true").Run(), os.ErrPermission)
	},
	// Goroutines run on many threads; each one has to be locked.
	"threads": func(dir string) error {
		start, results := make(chan struct{}), make(chan error)
		for range 20 {
			go func() {
				// Blocking in a system call keeps the thread busy, so the
				// goroutines really are on different threads.
				_ = syscall.Nanosleep(&syscall.Timespec{Nsec: 2e8}, nil)
				<-start
				_, err := os.ReadFile(filepath.Join(dir, "home", "file"))
				_, socketErr := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM, 0)
				results <- errors.Join(refused("read elsewhere", err, os.ErrPermission), refused("local socket", socketErr, unix.EAFNOSUPPORT))
			}()
		}
		if err := lock(options(dir)); err != nil {
			return err
		}
		close(start)
		for range 20 {
			if err := <-results; err != nil {
				return err
			}
		}
		return nil
	},
	"calls": func(dir string) error {
		if err := lock(options(dir)); err != nil {
			return err
		}
		_, err := net.Dial("unix", filepath.Join(dir, "data", "socket"))
		if err := refused("local socket", err, unix.EAFNOSUPPORT); err != nil {
			return err
		}
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return fmt.Errorf("network must keep working: %w", err)
		}
		defer listener.Close()
		connection, err := net.Dial("tcp", listener.Addr().String())
		if err != nil {
			return fmt.Errorf("network must keep working: %w", err)
		}
		_ = connection.Close()
		_, _, errno := unix.Syscall6(unix.SYS_PTRACE, unix.PTRACE_TRACEME, 0, 0, 0, 0, 0)
		if err := refused("trace", errno, unix.EPERM); err != nil {
			return err
		}
		_, _, errno = unix.Syscall(unix.SYS_IO_URING_SETUP, 1, 0, 0)
		return refused("io_uring", errno, unix.EPERM)
	},
	"own program": func(dir string) error {
		o := options(dir)
		o.OwnProgram = true
		if err := lock(o); err != nil {
			return err
		}
		command := exec.Command("/proc/self/exe")
		command.Env = []string{"SANDBOX_CHECK=reader", "SANDBOX_DIR=" + dir}
		if out, err := command.CombinedOutput(); err != nil {
			return fmt.Errorf("own program: %w: %s", err, out)
		}
		return refused("run another program", exec.Command("/bin/true").Run(), os.ErrPermission)
	},
	"reader": func(dir string) error {
		if err := LockReader(); err != nil {
			return err
		}
		for _, path := range []string{"/etc/hosts", "/proc/self/status", filepath.Join(dir, "data", "file")} {
			_, err := os.ReadFile(path)
			if err := refused("read "+path, err, os.ErrPermission); err != nil {
				return err
			}
		}
		if err := refused("write", os.WriteFile(filepath.Join(dir, "data", "new"), nil, 0o600), os.ErrPermission); err != nil {
			return err
		}
		for name, family := range map[string]int{"internet": unix.AF_INET, "internet 6": unix.AF_INET6, "local": unix.AF_UNIX, "netlink": unix.AF_NETLINK} {
			_, err := unix.Socket(family, unix.SOCK_DGRAM, 0)
			if err := refused(name+" socket", err, unix.EPERM); err != nil {
				return err
			}
		}
		return refused("run a program", exec.Command("/proc/self/exe").Run(), os.ErrPermission, unix.EPERM)
	},
	"sockets kept": func(dir string) error {
		o := options(dir)
		o.LocalSockets = true
		if err := lock(o); err != nil {
			return err
		}
		fd, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM, 0)
		if err != nil {
			return err
		}
		return unix.Close(fd)
	},
}

func TestLockAllowsOnlyOwnFiles(t *testing.T)   { runCheck(t, "files") }
func TestLockCoversEveryThread(t *testing.T)    { runCheck(t, "threads") }
func TestLockRefusesUnneededCalls(t *testing.T) { runCheck(t, "calls") }
func TestLockCanKeepLocalSockets(t *testing.T)  { runCheck(t, "sockets kept") }

func TestReadablePathsFollowLinksAndSkipEmpty(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "archive"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "live"), 0o700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "archive", "key2.pem")
	if err := os.WriteFile(target, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "live", "key.pem")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(directories([]string{"", link}), " ")
	for _, want := range []string{filepath.Join(dir, "live"), filepath.Join(dir, "archive")} {
		if !strings.Contains(got, want) {
			t.Errorf("%s missing from %s", want, got)
		}
	}
}

// The released helper is static. A program with shared libraries also needs
// the system's loader, which the lock refuses: it could start other programs.
// So this check needs a static build, however the tests themselves were built.
func TestLockCanStartItselfButNothingElse(t *testing.T) {
	program := filepath.Join(t.TempDir(), "sandbox.test")
	build := exec.Command("go", "test", "-c", "-o", program, ".")
	build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOFLAGS=")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	runCheckWith(t, program, "own program")
}

func TestReaderHasNoFilesNetworkOrPrograms(t *testing.T) { runCheck(t, "reader") }
