package database

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

// Foreground write priority. SQLite has one write lock and no priorities, so
// a user action could wait behind background sync's transactions. User-facing
// writes mark themselves foreground; background work calls
// YieldToForeground before each of its short transactions and waits, bounded,
// while any foreground write is in flight. Reads never wait (WAL).
var foregroundWrites atomic.Int64

// BeginForeground marks a user-facing write as in flight. Call the returned
// function when it ends; extra calls are no-ops.
func BeginForeground() (done func()) {
	foregroundWrites.Add(1)
	var once sync.Once
	return func() { once.Do(func() { foregroundWrites.Add(-1) }) }
}

// YieldToForeground waits while foreground writes are in flight, at most
// maxWait, and returns early when ctx ends.
func YieldToForeground(ctx context.Context, maxWait time.Duration) {
	if foregroundWrites.Load() <= 0 {
		return
	}
	deadline := time.NewTimer(maxWait)
	defer deadline.Stop()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for foregroundWrites.Load() > 0 {
		select {
		case <-ctx.Done():
			return
		case <-deadline.C:
			return
		case <-tick.C:
		}
	}
}

// ForegroundWritesInFlight reports how many foreground writes are running.
func ForegroundWritesInFlight() int64 { return foregroundWrites.Load() }
