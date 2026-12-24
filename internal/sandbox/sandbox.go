// Package sandbox lets the Linux helper give up rights it does not need, so
// that a flaw in handling hostile mail does not hand over the whole account.
//
// The helper locks itself instead of relying on its systemd unit: directives
// such as ProtectSystem need privileges a user service does not have, and
// systemd then starts the service without them and without an error. It also
// means an installed helper gets the lock with an update.
package sandbox

// Options lists what the helper itself still needs.
type Options struct {
	// Writable directories: mail data, queue, diagnostics.
	Writable []string
	// Readable directories or files, such as TLS certificates. A file's
	// directory is opened up too, because renewed files replace the old ones.
	Readable []string
	// LocalSockets keeps Unix sockets usable. Only a helper whose passwords
	// are in the desktop keyring needs it: the same socket also reaches the
	// user's service manager, which can start programs outside the lock.
	LocalSockets bool
	// OwnProgram lets the helper start itself again, to read mail in a
	// process of its own. That process inherits this lock.
	OwnProgram bool

	noTempDir bool // tests keep their files in the temporary directory
}

// Status says which parts of the lock are in force.
type Status struct {
	// Files: only the listed directories can be opened, nothing can be run.
	Files bool
	// Calls: local sockets (unless kept) and calls that a mail helper never
	// makes, such as tracing other programs, are refused.
	Calls bool
}
