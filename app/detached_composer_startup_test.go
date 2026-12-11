package app

import (
	"context"
	"testing"
	"time"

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
