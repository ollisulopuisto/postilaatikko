package sync

import (
	"context"
	gosync "sync"
	"time"
)

// folderLocks serializes sync runs per folder. Two engine.SyncMessages runs
// overlapping on one folder corrupt state three ways: duplicate attachment
// rows (plain INSERT, body_fetched=1 set in a separate transaction),
// body_fetched resets via the header Upsert's ON CONFLICT clause, and
// last-writer-wins rollback of the UIDNext/FlagsSyncModSeq watermarks. The
// caller-side tracking maps (app syncContexts, scheduler syncing) are
// mutually blind and two engine call sites are tracked by neither, so the
// serialization lives here at the single choke point.
//
// Channel-based rather than a mutex so waiters can abandon on context
// cancellation (a blocked mutex acquire is uncancellable).
//
// User actions take a lock with lockForeground: while one waits, background
// lock calls for the same key hold back, so the action gets the lock as soon
// as the current holder releases it instead of queuing behind sync rounds.
type folderLocks struct {
	mu         gosync.Mutex
	locks      map[string]chan struct{} // key -> held marker (cap-1 channel)
	foreground map[string]int           // key -> user actions waiting
}

// lock acquires the lock for key, waiting until the current holder releases
// or ctx is cancelled. On success it returns the release func; on
// cancellation it returns ctx's error and the lock is untouched.
func (l *folderLocks) lock(ctx context.Context, key string) (func(), error) {
	ch := l.channel(key)
	for {
		if l.foregroundWaiting(key) {
			if err := sleepCtx(ctx, 5*time.Millisecond); err != nil {
				return nil, err
			}
			continue
		}
		select {
		case ch <- struct{}{}:
			if l.foregroundWaiting(key) {
				// A user action arrived while this waited: let it go first.
				<-ch
				continue
			}
			return func() { <-ch }, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(20 * time.Millisecond):
			// Re-check for a foreground waiter that arrived meanwhile.
		}
	}
}

// lockForeground acquires the lock for a user action, ahead of background
// waiters for the same key.
func (l *folderLocks) lockForeground(ctx context.Context, key string) (func(), error) {
	ch := l.channel(key)
	l.mu.Lock()
	if l.foreground == nil {
		l.foreground = map[string]int{}
	}
	l.foreground[key]++
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		l.foreground[key]--
		if l.foreground[key] <= 0 {
			delete(l.foreground, key)
		}
		l.mu.Unlock()
	}()
	select {
	case ch <- struct{}{}:
		return func() { <-ch }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (l *folderLocks) channel(key string) chan struct{} {
	l.mu.Lock()
	defer l.mu.Unlock()
	ch, ok := l.locks[key]
	if !ok {
		// Entries live for the process (bounded by folder count), matching
		// flagSweepCounter's lifetime.
		ch = make(chan struct{}, 1)
		l.locks[key] = ch
	}
	return ch
}

func (l *folderLocks) foregroundWaiting(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.foreground[key] > 0
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
