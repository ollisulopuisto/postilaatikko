//go:build darwin

package platform

import (
	"errors"
	"fmt"
	"time"

	"golang.org/x/sys/unix"
)

const quarantineAttribute = "com.apple.quarantine"

// MarkDownloaded records that a newly written file came from outside this Mac,
// as a browser does for a download. macOS then checks a program in it before
// the first run. An earlier mark is replaced: it was about the old content.
func MarkDownloaded(path string) error { return setQuarantine(path, 0) }

// EnsureMarkedDownloaded marks a file that has no mark yet. An earlier mark is
// kept: it may hold the user's own approval of this file.
func EnsureMarkedDownloaded(path string) error {
	err := setQuarantine(path, unix.XATTR_CREATE)
	if errors.Is(err, unix.EEXIST) {
		return nil
	}
	return err
}

func setQuarantine(path string, flags int) error {
	// 0081: downloaded, not yet approved by the user.
	mark := fmt.Sprintf("0081;%08x;Postilaatikko;", time.Now().Unix())
	if err := unix.Setxattr(path, quarantineAttribute, []byte(mark), flags); err != nil {
		return fmt.Errorf("mark file as downloaded: %w", err)
	}
	return nil
}
