package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
)

type emitted struct {
	name string
	data any
}

type recorder struct {
	mu     sync.Mutex
	events []emitted
}

func (r *recorder) emit(name string, data any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, emitted{name, data})
}

func (r *recorder) names() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.events))
	for i, e := range r.events {
		out[i] = e.name
	}
	return out
}

func (r *recorder) synced() map[string]int {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string]int{}
	for _, e := range r.events {
		if e.name == "folder:synced" {
			m := e.data.(map[string]string)
			out[m["accountId"]+"/"+m["folderId"]]++
		}
	}
	return out
}

// New mail on the helper reaches the visible list: each changed folder gets
// one folder:synced (bursts coalesced), a resync reloads everything, and
// Later-queue changes refresh the queues.
func TestMailboxEventsReachTheUI(t *testing.T) {
	rec := &recorder{}
	calls := 0
	subscribe := func(ctx context.Context, after uint64, on func(v1.MailboxEvent) error) error {
		calls++
		if calls > 1 {
			<-ctx.Done()
			return ctx.Err()
		}
		for _, ev := range []v1.MailboxEvent{
			{Sequence: 1, Type: v1.EventMailboxChanged, AccountID: "a", FolderID: "inbox"},
			{Sequence: 2, Type: v1.EventMailboxChanged, AccountID: "a", FolderID: "inbox"},
			{Sequence: 3, Type: v1.EventMailboxChanged, AccountID: "b", FolderID: "work"},
			{Sequence: 4, Type: v1.EventTriageChanged},
			{Sequence: 5, Type: v1.EventResync},
			{Sequence: 6, Type: v1.EventScheduledSendChanged},
		} {
			if err := on(ev); err != nil {
				return err
			}
		}
		<-ctx.Done()
		return ctx.Err()
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		relayMailboxEvents(ctx, subscribe, rec.emit, eventRelayOptions{Coalesce: 20 * time.Millisecond, Backoff: time.Millisecond})
		close(done)
	}()
	deadline := time.Now().Add(2 * time.Second)
	for len(rec.synced()) < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(60 * time.Millisecond)
	cancel()
	<-done

	synced := rec.synced()
	if synced["a/inbox"] != 1 || synced["b/work"] != 1 || len(synced) != 2 {
		t.Fatalf("folder:synced = %v, want one per changed folder", synced)
	}
	names := rec.names()
	for _, want := range []string{"readLater:refresh", "replyLater:refresh", "mail:reconciled", "scheduled:changed"} {
		found := false
		for _, n := range names {
			found = found || n == want
		}
		if !found {
			t.Errorf("missing %s in %v", want, names)
		}
	}
}

// A dropped stream reconnects from the last event it saw.
func TestMailboxEventsReconnectFromLastSequence(t *testing.T) {
	var afters []uint64
	var mu sync.Mutex
	subscribe := func(ctx context.Context, after uint64, on func(v1.MailboxEvent) error) error {
		mu.Lock()
		afters = append(afters, after)
		n := len(afters)
		mu.Unlock()
		if n == 1 {
			_ = on(v1.MailboxEvent{Sequence: 41, Type: v1.EventMailboxChanged, AccountID: "a", FolderID: "inbox"})
			return errors.New("connection reset")
		}
		<-ctx.Done()
		return ctx.Err()
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		relayMailboxEvents(ctx, subscribe, (&recorder{}).emit, eventRelayOptions{Coalesce: time.Millisecond, Backoff: time.Millisecond})
		close(done)
	}()
	deadline := time.Now().Add(2 * time.Second)
	for {
		mu.Lock()
		n := len(afters)
		mu.Unlock()
		if n >= 2 || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done
	mu.Lock()
	defer mu.Unlock()
	if len(afters) < 2 || afters[0] != 0 || afters[1] != 41 {
		t.Fatalf("subscribed after %v, want [0 41 ...]", afters)
	}
}
