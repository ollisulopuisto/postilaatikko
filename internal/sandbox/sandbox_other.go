//go:build !linux

package sandbox

import "errors"

// Lock is only available on Linux.
func Lock(Options) (Status, error) { return Status{}, errors.ErrUnsupported }

// LockReader is only available on Linux.
func LockReader() error { return errors.ErrUnsupported }
