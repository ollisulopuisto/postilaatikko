package gmail

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Budget is shared by all clients for one account. Pace quota UNITS, not request
// counts: current projects charge 20/60 units per metadata/body get and 40 per
// thread get. 70 units/sec leaves headroom below Google's 6000/user/min limit.
// FIFO reservations prevent small background reads starving a requested body.
//
// Calls made for a user action (WithForeground) do not queue behind that
// backlog: they wait only for a server cooldown and, past foregroundAhead, for
// earlier foreground calls. They push the background cursor back by their cost.
type Budget struct {
	mu                         sync.Mutex
	next, fgNext, blockedUntil time.Time
}

// unitsPerSecond is the pace, and foregroundAhead what a person's calls can use
// ahead of it. Google's limit is for a minute, so a few calls can go at once;
// a minute's pace and this together stay well below the limit.
const (
	unitsPerSecond  = 70
	foregroundAhead = 600
)

func quotaSpan(units int) time.Duration {
	return time.Duration(units) * time.Second / unitsPerSecond
}

type foregroundKey struct{}
type waitStatsKey struct{}

// WithForeground marks Gmail calls made with ctx as a user action's.
func WithForeground(ctx context.Context) context.Context {
	return context.WithValue(ctx, foregroundKey{}, true)
}

func isForeground(ctx context.Context) bool {
	v, _ := ctx.Value(foregroundKey{}).(bool)
	return v
}

// WaitStats accumulates how long calls made with a context waited for quota.
type WaitStats struct {
	mu     sync.Mutex
	calls  int
	waited time.Duration
}

// WithWaitStats records the quota waits of calls made with ctx into stats.
func WithWaitStats(ctx context.Context, stats *WaitStats) context.Context {
	return context.WithValue(ctx, waitStatsKey{}, stats)
}

func (s *WaitStats) add(d time.Duration) {
	s.mu.Lock()
	s.calls++
	s.waited += d
	s.mu.Unlock()
}

// Calls reports how many Gmail calls were paced.
func (s *WaitStats) Calls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

// Waited reports the total time those calls waited for quota.
func (s *WaitStats) Waited() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.waited
}

// reserveForeground books a user action's call: after any cooldown, and after
// earlier foreground calls only when they have used foregroundAhead. It does
// not wait for the background backlog, which moves back by the same cost so
// the overall pace holds.
func (b *Budget) reserveForeground(now time.Time, cost int) time.Time {
	b.mu.Lock()
	defer b.mu.Unlock()
	ready := now
	if paced := b.fgNext.Add(-quotaSpan(foregroundAhead)); paced.After(ready) {
		ready = paced
	}
	if b.blockedUntil.After(ready) {
		ready = b.blockedUntil
	}
	span := quotaSpan(cost)
	if b.fgNext.Before(ready) {
		b.fgNext = ready
	}
	b.fgNext = b.fgNext.Add(span)
	if b.next.Before(ready) {
		b.next = ready
	}
	b.next = b.next.Add(span)
	return ready
}

func NewBudget() *Budget { return &Budget{} }

func (b *Budget) Paused() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.blockedUntil.After(time.Now())
}
func (b *Budget) reserve(now time.Time, cost int) time.Time {
	b.mu.Lock()
	defer b.mu.Unlock()
	ready := b.next
	if now.After(ready) {
		ready = now
	}
	if b.blockedUntil.After(ready) {
		ready = b.blockedUntil
	}
	b.next = ready.Add(quotaSpan(cost))
	return ready
}
func (b *Budget) Cooldown(delay time.Duration) {
	if delay < time.Minute {
		delay = time.Minute
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	until := time.Now().Add(delay)
	if until.After(b.blockedUntil) {
		b.blockedUntil = until
	}
}
func (b *Budget) Wait(ctx context.Context, method, path string, query url.Values) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	started := time.Now()
	if stats, ok := ctx.Value(waitStatsKey{}).(*WaitStats); ok && stats != nil {
		defer func() { stats.add(time.Since(started)) }()
	}
	reserve := b.reserve
	if isForeground(ctx) {
		reserve = b.reserveForeground
	}
	ready := reserve(time.Now(), quotaCost(method, path, query))
	for {
		if err := sleepContext(ctx, max(time.Duration(0), time.Until(ready))); err != nil {
			return err
		}
		b.mu.Lock()
		blocked := b.blockedUntil
		b.mu.Unlock()
		if !blocked.After(time.Now()) {
			return nil
		}
		// Re-reserve after a server cooldown to avoid releasing all pending calls
		// at the same instant when that cooldown expires.
		ready = reserve(time.Now(), quotaCost(method, path, query))
	}
}

func quotaCost(method, path string, query url.Values) int {
	if method == http.MethodGet {
		switch {
		case path == "/profile":
			return 1
		case path == "/history":
			return 2
		case strings.HasPrefix(path, "/labels"):
			return 1
		case path == "/messages", path == "/drafts":
			return 5
		case path == "/threads":
			return 10
		case strings.Contains(path, "/attachments/"):
			return 20
		case strings.HasPrefix(path, "/threads/"):
			if query.Get("format") == "full" {
				return 120
			}
			return 40
		case strings.HasPrefix(path, "/messages/"), strings.HasPrefix(path, "/drafts/"):
			if query.Get("format") == "full" || query.Get("format") == "raw" || query.Get("format") == "html" {
				return 60
			}
			return 20
		}
	}
	switch {
	case strings.HasSuffix(path, "/send"):
		return 100
	case strings.HasSuffix(path, "/batchModify"), strings.HasSuffix(path, "/batchDelete"):
		return 50
	case strings.HasSuffix(path, "/insert"), strings.HasSuffix(path, "/import"):
		return 25
	case strings.HasSuffix(path, "/modify"):
		return 5
	case strings.HasPrefix(path, "/labels"):
		return 5
	case strings.HasPrefix(path, "/drafts"):
		return 15
	}
	return 100 // conservative admission for future methods
}
