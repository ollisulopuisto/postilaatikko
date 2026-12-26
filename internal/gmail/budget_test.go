package gmail

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sync/atomic"
	"testing"
	"time"
)

func TestQuotaCostsIncludeFormatMultipliers(t *testing.T) {
	for _, test := range []struct {
		method, path, format string
		want                 int
	}{
		{"GET", "/messages/id", "metadata", 20}, {"GET", "/messages/id", "full", 60}, {"GET", "/messages/id", "raw", 60},
		{"GET", "/threads/id", "metadata", 40}, {"GET", "/threads/id", "full", 120}, {"GET", "/messages", "", 5}, {"GET", "/threads", "", 10}, {"POST", "/messages/send", "", 100},
		{"POST", "/messages/id/modify", "", 5}, {"POST", "/messages/batchModify", "", 50},
	} {
		if got := quotaCost(test.method, test.path, url.Values{"format": {test.format}}); got != test.want {
			t.Fatalf("%+v cost %d", test, got)
		}
	}
}

func TestBudgetSharesReservationsAndCooldown(t *testing.T) {
	b := NewBudget()
	now := time.Now()
	one := b.reserve(now, 70)
	two := b.reserve(now, 70)
	if !one.Equal(now) || two.Sub(one) != time.Second {
		t.Fatalf("reservation %s %s", one, two)
	}
	b.Cooldown(time.Minute)
	if next := b.reserve(time.Now(), 20); next.Before(now.Add(59 * time.Second)) {
		t.Fatalf("cooldown bypassed %s", next)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := b.Wait(ctx, http.MethodGet, "/messages/id", nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel %v", err)
	}
}

func TestRateLimitPausesOtherClientsWithoutImmediateRetry(t *testing.T) {
	calls := 0
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(403)
		_, _ = w.Write([]byte(`{"error":{"errors":[{"reason":"rateLimitExceeded"}],"message":"quota"}}`))
	})
	budget := NewBudget()
	c.Budget = budget
	if _, err := c.Search(context.Background(), SearchRequest{}); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("quota error %v", err)
	}
	if calls != 1 {
		t.Fatalf("immediate quota retries: %d", calls)
	}
	other := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { t.Error("shared cooldown bypassed") })
	other.Budget = budget
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if _, err := other.Search(ctx, SearchRequest{}); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("cooldown cancellation %v", err)
	}
}

func TestMetadataBatchStopsOnQuotaAndPreservesCause(t *testing.T) {
	var calls atomic.Int32
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(403)
		_, _ = w.Write([]byte(`{"error":{"errors":[{"reason":"rateLimitExceeded"}]}}`))
	})
	c.Budget = NewBudget()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	ids := make([]string, 100)
	for i := range ids {
		ids[i] = fmt.Sprint(i)
	}
	start := time.Now()
	_, err := c.Metadata(ctx, ids)
	if !errors.Is(err, ErrRateLimited) || calls.Load() != 1 || time.Since(start) > 500*time.Millisecond {
		t.Fatalf("batch did not stop on quota: %v requests %d elapsed %s", err, calls.Load(), time.Since(start))
	}
}

// A user action's Gmail call does not queue behind background reservations;
// it only respects a server cooldown. Its waits are reported to the caller.
func TestForegroundCallsSkipBackgroundBacklog(t *testing.T) {
	b := NewBudget()
	now := time.Now()
	for range 10 {
		b.reserve(now, 700) // 100 s of background work queued
	}
	stats := &WaitStats{}
	ctx, cancel := context.WithTimeout(WithWaitStats(WithForeground(context.Background()), stats), time.Second)
	defer cancel()
	start := time.Now()
	if err := b.Wait(ctx, http.MethodPost, "/messages/batchModify", nil); err != nil {
		t.Fatalf("foreground call waited behind background: %v", err)
	}
	if time.Since(start) > 200*time.Millisecond {
		t.Fatalf("foreground call took %v", time.Since(start))
	}
	if stats.Calls() != 1 {
		t.Fatalf("wait stats calls = %d", stats.Calls())
	}
	if next := b.reserve(time.Now(), 0); next.Before(now.Add(99 * time.Second)) {
		t.Fatalf("background backlog lost: next %s", next.Sub(now))
	}
}

// A person's actions come in bursts: a few go out at once, and the pace holds
// only when there are many.
func TestAFewUserActionsDoNotWaitForEachOther(t *testing.T) {
	b, now := NewBudget(), time.Now()
	atOnce := func(now time.Time) int {
		n := 0
		for n < 100 && b.reserveForeground(now, 50).Equal(now) {
			n++
		}
		return n
	}
	if n := atOnce(now); n != 13 { // 600 units ahead, and one more call
		t.Errorf("%d changes went out at once, want 13", n)
	}
	if n := atOnce(now); n != 0 {
		t.Errorf("%d more changes went out at once", n)
	}
	if n := atOnce(now.Add(time.Minute)); n != 13 {
		t.Errorf("%d changes went out at once a minute later, want 13", n)
	}
}

// Google allows 6000 units a minute, however busy both queues are.
func TestBothQueuesStayUnderGooglesLimit(t *testing.T) {
	type call struct {
		at   time.Duration
		cost int
	}
	b, start, calls := NewBudget(), time.Now(), []call{}
	var background, foreground time.Duration
	for at := time.Duration(0); at < 5*time.Minute; at += 10 * time.Millisecond {
		if at >= background {
			background = b.reserve(start.Add(at), 60).Sub(start)
			calls = append(calls, call{background, 60})
		}
		if at >= time.Minute && at >= foreground { // after a quiet minute, all at once
			foreground = b.reserveForeground(start.Add(at), 50).Sub(start)
			calls = append(calls, call{foreground, 50})
		}
	}
	most := 0
	for _, first := range calls {
		units := 0
		for _, c := range calls {
			if c.at >= first.at && c.at < first.at+time.Minute {
				units += c.cost
			}
		}
		most = max(most, units)
	}
	if most > 6000 || most < 4200 {
		t.Errorf("the busiest minute used %d units", most)
	}
}
