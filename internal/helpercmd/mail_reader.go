package helpercmd

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"

	"github.com/ollisulopuisto/postilaatikko/internal/mailreader"
)

const mailReaderMessage = "Mail is read in a separate process without files or network."

// startMailReader returns nil if mail has to be read in this process: on
// other systems than Linux, or if the separate process does not work here.
func startMailReader() *mailreader.Pool {
	if runtime.GOOS != "linux" {
		return nil
	}
	pool := mailreader.NewPool(func() *exec.Cmd {
		// The running program itself: an update may have replaced the file.
		command := exec.Command("/proc/self/exe", mailreader.Command)
		command.Dir = "/"
		command.Env = []string{} // nothing of ours, and not nil, which means all
		command.Stderr = os.Stderr
		return command
	})
	locked, detail, err := pool.Check()
	switch {
	case err != nil:
		pool.Close()
		fmt.Fprintf(os.Stderr, "Mail is read in the helper itself, because a separate process did not work: %v\n", err)
		return nil
	case !locked:
		fmt.Fprintf(os.Stderr, "Mail is read in a separate process, but the process is not locked: %s\n", detail)
	default:
		fmt.Fprintln(os.Stderr, mailReaderMessage)
	}
	return pool
}
