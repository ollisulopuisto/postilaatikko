package app

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/ipc"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"
)

// Popping a message out to its own window must show the window at once. The
// window used to stay invisible while startup connected to the main app and
// loaded the draft through the helper: each call may wait up to 2 minutes,
// so a slow helper hid the window for minutes.
func TestDetachedComposerStartupDoesNotWaitForInitialLoad(t *testing.T) {
	c := NewComposerApp(ComposerConfig{AccountID: "a", DraftID: "d1"}, nil)
	release := make(chan struct{})
	c.initialize = func(context.Context) { <-release }
	done := make(chan struct{})
	go func() { c.Startup(context.Background()); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Startup waited for the initial load")
	}
	close(release)
}

// The draft loaded at startup is what the window shows: no second helper
// round-trip, so a slow helper is waited on once, not twice.
func TestDetachedComposerShowsTheDraftLoadedAtStartup(t *testing.T) {
	c := NewComposerApp(ComposerConfig{AccountID: "a", DraftID: "d1"}, nil)
	c.initialMessage = &smtp.ComposeMessage{Subject: "Kesken"}
	c.initStarted.Store(true)
	close(c.initDone)
	got, err := c.GetDraft()
	if err != nil || got == nil || got.Subject != "Kesken" {
		t.Fatalf("want the startup draft, got %+v %v", got, err)
	}
}

// scriptedParent answers a compose window's calls in order.
type scriptedParent struct {
	ipc.Client
	replies []func() (*ipc.Message, error)
}

func (p *scriptedParent) Send(ipc.Message) error { return nil }

func (p *scriptedParent) SendAndWait(context.Context, ipc.Message) (*ipc.Message, error) {
	next := p.replies[0]
	p.replies = p.replies[1:]
	return next()
}

// Owner report 2026-12-22: a popped-out window opened empty when its draft did
// not load, still tied to the saved draft, so a save or discard there could
// destroy it. A draft that did not load is an error, and asking again retries.
func TestDetachedComposerReportsADraftThatDidNotLoad(t *testing.T) {
	timeout := func() (*ipc.Message, error) { return nil, errors.New("helper timed out") }
	missing := func() (*ipc.Message, error) { return &ipc.Message{Payload: json.RawMessage("null")}, nil }
	found := func() (*ipc.Message, error) {
		raw, err := json.Marshal(DraftEditResult{DraftID: "d1", Revision: "r2", Message: &smtp.ComposeMessage{Subject: "Kesken"}})
		return &ipc.Message{Payload: raw}, err
	}
	c := NewComposerApp(ComposerConfig{AccountID: "a", DraftID: "d1"}, nil)
	c.ctx = context.Background()
	c.ipcClient = &scriptedParent{replies: []func() (*ipc.Message, error){timeout, timeout, missing, found}}
	if err := c.loadInitialData(); err == nil {
		t.Fatal("startup load: want an error")
	}
	for _, name := range []string{"timed out", "missing"} {
		if got, err := c.GetDraft(); err == nil || got != nil {
			t.Fatalf("%s: want an error, got %+v", name, got)
		}
	}
	got, err := c.GetDraft()
	if err != nil || got == nil || got.Subject != "Kesken" {
		t.Fatalf("retry: want the draft, got %+v %v", got, err)
	}
	if c.currentDraft == nil || c.currentDraft.StorageVersion != "r2" {
		t.Fatalf("retry must restore the draft's revision, got %+v", c.currentDraft)
	}
}
