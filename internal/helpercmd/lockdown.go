package helpercmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/ollisulopuisto/postilaatikko/internal/perflog"
	"github.com/ollisulopuisto/postilaatikko/internal/platform"
	"github.com/ollisulopuisto/postilaatikko/internal/sandbox"
)

// lockdownEnv set to "off" starts the helper without the lock, for finding
// out whether the lock is behind a problem.
const lockdownEnv = "POSTILAATIKKO_HELPER_LOCKDOWN"

func lockOptions(data, queue string, usesKeyring bool, credentials []string) sandbox.Options {
	options := sandbox.Options{Writable: []string{data, queue}, Readable: credentials, LocalSockets: usesKeyring, OwnProgram: true}
	// The database can be a link to a file on another disk.
	if database, err := filepath.EvalSymlinks(platform.DatabaseFile(data)); err == nil {
		options.Writable = append(options.Writable, filepath.Dir(database))
	}
	// A performance recording can start at any time, so its folder must exist.
	if root, err := perflog.Root(); err == nil && os.MkdirAll(root, 0o700) == nil {
		options.Writable = append(options.Writable, root)
	}
	return options
}

const lockedMessage = "The helper is locked to its own files."

// lockHelper limits this process to its own files. Mail keeps running if the
// computer cannot do it. One line at every start says which it was, at any
// log level: a lock that is silently missing is worse than none.
func lockHelper(options sandbox.Options) {
	if os.Getenv(lockdownEnv) == "off" {
		fmt.Fprintln(os.Stderr, "The helper runs without its lock, because "+lockdownEnv+" is off.")
		return
	}
	status, err := sandbox.Lock(options)
	if err != nil {
		fmt.Fprintf(os.Stderr, "The helper is not fully locked to its own files (files: %t, system calls: %t): %v\n", status.Files, status.Calls, err)
		return
	}
	fmt.Fprintln(os.Stderr, lockedMessage)
}
