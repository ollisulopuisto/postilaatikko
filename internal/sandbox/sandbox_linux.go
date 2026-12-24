//go:build linux

package sandbox

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"unsafe"

	"github.com/landlock-lsm/go-landlock/landlock"
	"golang.org/x/sys/unix"
)

const readOnly = landlock.AccessFSSet(unix.LANDLOCK_ACCESS_FS_READ_FILE | unix.LANDLOCK_ACCESS_FS_READ_DIR)

// systemReadable is what Go's resolver, TLS, time zones and runtime read.
var systemReadable = []string{
	"/etc", "/usr/share", "/usr/local/share", "/usr/lib/ssl", "/var/lib/ca-certificates",
	"/run/systemd/resolve", "/run/resolvconf", "/run/NetworkManager",
	"/proc/self", "/sys/fs/cgroup", "/sys/devices/system/cpu", "/sys/kernel/mm",
	"/dev/urandom", "/dev/random",
}

func supported() bool {
	abi, _, errno := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, 0, 0, unix.LANDLOCK_CREATE_RULESET_VERSION)
	return errno == 0 && int(abi) >= 1
}

// Lock takes away, for the rest of this process's life, every right that is
// not in options. Older kernels support less; Status tells what is in force.
func Lock(options Options) (Status, error) {
	var status Status
	if !supported() {
		// Without the file lock the rest would promise more than it holds.
		return status, fmt.Errorf("this kernel has no Landlock: %w", errors.ErrUnsupported)
	}
	readable := slices.Concat(systemReadable, directories(options.Readable), directories([]string{
		"/etc/resolv.conf", "/etc/localtime", os.Getenv("SSL_CERT_FILE"), os.Getenv("ZONEINFO"),
	}))
	if dir := os.Getenv("SSL_CERT_DIR"); dir != "" {
		readable = append(readable, filepath.SplitList(dir)...)
	}
	writable := slices.Clone(options.Writable)
	if !options.noTempDir {
		// SQLite sorts large results in a temporary file.
		writable = append(writable, os.TempDir(), "/var/tmp")
	}
	rules := []landlock.Rule{landlock.RWFiles("/dev/null").IgnoreIfMissing()}
	for _, path := range readable {
		rules = append(rules, readRule(path))
	}
	for _, path := range writable {
		rules = append(rules, writeRule(path))
	}
	if options.LocalSockets {
		if runtimeDir := os.Getenv("XDG_RUNTIME_DIR"); runtimeDir != "" {
			rules = append(rules, landlock.PathAccess(readOnly, runtimeDir).WithResolveUnix().IgnoreIfMissing())
		}
	}
	if options.OwnProgram {
		// The running program itself, also after an update replaced the file.
		rules = append(rules, landlock.PathAccess(unix.LANDLOCK_ACCESS_FS_EXECUTE|unix.LANDLOCK_ACCESS_FS_READ_FILE, "/proc/self/exe"))
	}
	config := landlock.V11.BestEffort()
	if err := config.RestrictPaths(rules...); err != nil {
		return status, fmt.Errorf("limit file access: %w", err)
	}
	status.Files = true
	if !options.LocalSockets {
		// No signals or abstract sockets to programs outside either.
		if err := config.RestrictScoped(); err != nil {
			return status, fmt.Errorf("limit reach to other programs: %w", err)
		}
	}
	if err := refuseCalls(!options.LocalSockets); err != nil {
		return status, fmt.Errorf("limit system calls: %w", err)
	}
	status.Calls = true
	return status, nil
}

// readRule allows reading a directory with all it holds, or a single file. The
// kernel refuses the whole lock if a file is given a directory's rights.
func readRule(path string) landlock.Rule {
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		return landlock.PathAccess(unix.LANDLOCK_ACCESS_FS_READ_FILE, path).IgnoreIfMissing()
	}
	return landlock.PathAccess(readOnly, path).IgnoreIfMissing()
}

// LockReader is for a process that only computes: it closes all files, the
// network and other programs. What is already open, such as pipes, stays open.
func LockReader() error {
	if !supported() {
		return fmt.Errorf("this kernel has no Landlock: %w", errors.ErrUnsupported)
	}
	if err := landlock.V11.BestEffort().Restrict(); err != nil {
		return fmt.Errorf("limit access: %w", err)
	}
	if err := install(append(slices.Clone(refusedCalls), readerRefusedCalls...), false); err != nil {
		return fmt.Errorf("limit system calls: %w", err)
	}
	return nil
}

// writeRule is landlock.RWDirs without the right to run programs.
func writeRule(path string) landlock.Rule {
	return landlock.PathAccess(readOnly|
		unix.LANDLOCK_ACCESS_FS_WRITE_FILE|unix.LANDLOCK_ACCESS_FS_TRUNCATE|
		unix.LANDLOCK_ACCESS_FS_MAKE_DIR|unix.LANDLOCK_ACCESS_FS_MAKE_REG|unix.LANDLOCK_ACCESS_FS_MAKE_SYM|
		unix.LANDLOCK_ACCESS_FS_REMOVE_DIR|unix.LANDLOCK_ACCESS_FS_REMOVE_FILE, path).IgnoreIfMissing()
}

// directories returns the directory of every file, and of what it links to.
func directories(files []string) []string {
	var out []string
	for _, file := range files {
		if file == "" {
			continue
		}
		out = append(out, filepath.Dir(file))
		if resolved, err := filepath.EvalSymlinks(file); err == nil {
			out = append(out, filepath.Dir(resolved))
		}
	}
	return out
}

// refusedCalls are not needed by a mail helper and widen what a flaw could do.
var refusedCalls = []uint32{
	unix.SYS_PTRACE, unix.SYS_PROCESS_VM_READV, unix.SYS_PROCESS_VM_WRITEV,
	unix.SYS_IO_URING_SETUP, // could open sockets past the filter below
	unix.SYS_BPF, unix.SYS_PERF_EVENT_OPEN, unix.SYS_USERFAULTFD,
	unix.SYS_ADD_KEY, unix.SYS_REQUEST_KEY, unix.SYS_KEYCTL,
	unix.SYS_MOUNT, unix.SYS_UNSHARE, unix.SYS_SETNS,
}

// readerRefusedCalls would let a reading process reach anything but its pipes.
var readerRefusedCalls = []uint32{
	unix.SYS_SOCKET, unix.SYS_SOCKETPAIR, unix.SYS_CONNECT, unix.SYS_BIND, unix.SYS_LISTEN,
	unix.SYS_EXECVE, unix.SYS_EXECVEAT, unix.SYS_KILL, unix.SYS_PIDFD_OPEN,
}

// Offsets in the kernel's struct seccomp_data.
const (
	offsetNumber = 0
	offsetArch   = 4
	offsetArg0   = 16 // low half: both supported processors are little-endian
	x32Bit       = 0x40000000
)

func statement(code uint16, k uint32) unix.SockFilter { return unix.SockFilter{Code: code, K: k} }

func jump(code uint16, k uint32, yes, no uint8) unix.SockFilter {
	return unix.SockFilter{Code: unix.BPF_JMP | unix.BPF_K | code, K: k, Jt: yes, Jf: no}
}

func errnoAction(errno unix.Errno) uint32 { return unix.SECCOMP_RET_ERRNO | uint32(errno) }

// filter builds the program that the kernel runs before each system call.
func filter(arch uint32, refused []uint32, refuseLocalSockets bool) []unix.SockFilter {
	const load = unix.BPF_LD | unix.BPF_W | unix.BPF_ABS
	const ret = unix.BPF_RET | unix.BPF_K
	program := []unix.SockFilter{
		statement(load, offsetArch),
		jump(unix.BPF_JEQ, arch, 1, 0),
		statement(ret, errnoAction(unix.EPERM)), // another processor mode has other numbers
		statement(load, offsetNumber),
		jump(unix.BPF_JGE, x32Bit, 0, 1),
		statement(ret, errnoAction(unix.EPERM)),
	}
	for _, number := range refused {
		program = append(program, jump(unix.BPF_JEQ, number, 0, 1), statement(ret, errnoAction(unix.EPERM)))
	}
	if refuseLocalSockets {
		program = append(program,
			jump(unix.BPF_JEQ, unix.SYS_SOCKET, 0, 3),
			statement(load, offsetArg0),
			jump(unix.BPF_JEQ, unix.AF_UNIX, 0, 1),
			statement(ret, errnoAction(unix.EAFNOSUPPORT)),
		)
	}
	return append(program, statement(ret, unix.SECCOMP_RET_ALLOW))
}

func refuseCalls(refuseLocalSockets bool) error {
	return install(refusedCalls, refuseLocalSockets)
}

func install(refused []uint32, refuseLocalSockets bool) error {
	arch, ok := map[string]uint32{"amd64": unix.AUDIT_ARCH_X86_64, "arm64": unix.AUDIT_ARCH_AARCH64}[runtime.GOARCH]
	if !ok {
		return fmt.Errorf("%s: %w", runtime.GOARCH, errors.ErrUnsupported)
	}
	program := filter(arch, refused, refuseLocalSockets)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		return err
	}
	header := unix.SockFprog{Len: uint16(len(program)), Filter: &program[0]} //nolint:gosec // a fixed, short list
	thread, _, errno := unix.Syscall(unix.SYS_SECCOMP, unix.SECCOMP_SET_MODE_FILTER, unix.SECCOMP_FILTER_FLAG_TSYNC, uintptr(unsafe.Pointer(&header)))
	runtime.KeepAlive(program)
	if errno != 0 {
		return errno
	}
	if thread != 0 {
		return fmt.Errorf("thread %d could not be limited", thread)
	}
	return nil
}
