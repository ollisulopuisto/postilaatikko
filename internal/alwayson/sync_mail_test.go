package alwayson

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestWaitForSync(t *testing.T) {
	gone, leave := context.WithCancel(context.Background())
	leave()
	slow := func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
	fails := errors.New("sign in again")
	for _, c := range []struct {
		name   string
		ctx    context.Context
		sync   func(context.Context) error
		synced bool
		err    error
	}{
		{"in time", context.Background(), func(context.Context) error { return nil }, true, nil},
		{"failed", context.Background(), func(context.Context) error { return fails }, false, fails},
		{"the mail server was too slow", context.Background(), func(context.Context) error { return context.DeadlineExceeded }, false, context.DeadlineExceeded},
		{"not in time", context.Background(), slow, false, nil},
		{"nobody waits any more", gone, slow, false, context.Canceled},
	} {
		limit := time.Minute
		if c.name == "not in time" {
			limit = 10 * time.Millisecond
		}
		if synced, err := waitForSync(c.ctx, limit, c.sync); synced != c.synced || !errors.Is(err, c.err) || (err == nil) != (c.err == nil) {
			t.Errorf("%s: synced %t, error %v", c.name, synced, err)
		}
	}
	if _, err := (&SyncRuntime{}).SyncMail(context.Background(), "a"); err == nil {
		t.Error("a service that is not running synced mail")
	}
}
