//go:build darwin

package platform

import (
	"errors"
	"fmt"
	"time"

	"golang.org/x/sys/unix"
)

const quarantineAttribute = "com.apple.quarantine"

// MarkDownloaded records that a file came from outside this Mac, as a browser
// does for a download. macOS then checks a program in it before the first run.
// A mark that is already there is kept: it may hold the user's own approval.
func MarkDownloaded(path string) error {
	// 0081: downloaded, not yet approved by the user.
	mark := fmt.Sprintf("0081;%08x;Postilaatikko;", time.Now().Unix())
	err := unix.Setxattr(path, quarantineAttribute, []byte(mark), unix.XATTR_CREATE)
	if err != nil && !errors.Is(err, unix.EEXIST) {
		return fmt.Errorf("mark file as downloaded: %w", err)
	}
	return nil
}
