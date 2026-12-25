//go:build !windows

package platform

import (
	"fmt"
	"os"
	"syscall"
)

// ensurePrivateDir makes a folder only this user can use, or fails. In a shared
// place such as /tmp another user may have made a folder or link of that name.
func ensurePrivateDir(path string) error {
	if err := os.MkdirAll(path, 0o700); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	owner, ok := info.Sys().(*syscall.Stat_t)
	if !info.IsDir() || !ok || int(owner.Uid) != os.Getuid() {
		return fmt.Errorf("%s is not a folder of this user", path)
	}
	if info.Mode().Perm() != 0o700 {
		return os.Chmod(path, 0o700) //nolint:gosec // a folder needs the execute bit
	}
	return nil
}
