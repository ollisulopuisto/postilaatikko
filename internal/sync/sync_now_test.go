package sync

import (
	"context"
	"errors"
	"slices"
	gosync "sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
)

func startedScheduler(t *testing.T, b *gmailBox) *Scheduler {
	t.Helper()
	s := NewScheduler(b.engine, account.NewStore(b.db), folder.NewStore(b.db))
	s.SetConnectivityCheck(func() bool { return false }) // nothing on the timer
	s.Start(context.Background())
	t.Cleanup(s.Stop)
	return s
}

// Someone who presses Refresh waits for the sync and then has the new mail.
func TestSyncNowBringsNewMail(t *testing.T) {
	b := newGmailBox(t, true)
	b.sync()
	s := startedScheduler(t, b)
	b.labels["new"], b.added = []string{"INBOX"}, []string{"new"}
	if err := s.SyncNow(context.Background(), "g"); err != nil {
		t.Fatal(err)
	}
	if got := b.announced(); !slices.Equal(got, []string{"new in inbox"}) {
		t.Errorf("after refresh: %v", got)
	}
}

// Many windows and quick presses make one sync, not one each.
func TestSyncNowDoesNotRepeatAFreshSync(t *testing.T) {
	b := newGmailBox(t, true)
	b.sync()
	s := startedScheduler(t, b)
	var syncs atomic.Int32
	b.asked = func(path string) {
		if path == "/history" {
			syncs.Add(1)
			time.Sleep(30 * time.Millisecond)
		}
	}
	var wg gosync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if err := s.SyncNow(context.Background(), "g"); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if err := s.SyncNow(context.Background(), "g"); err != nil || syncs.Load() != 1 {
		t.Errorf("%d syncs, error %v", syncs.Load(), err)
	}
	s.syncingMu.Lock()
	s.lastSync["g"] = syncResult{at: time.Now().Add(-syncNowFresh)}
	s.syncingMu.Unlock()
	if err := s.SyncNow(context.Background(), "g"); err != nil || syncs.Load() != 2 {
		t.Errorf("later: %d syncs, error %v", syncs.Load(), err)
	}
}

func TestSyncNowTellsWhatWentWrong(t *testing.T) {
	b := newGmailBox(t, true)
	b.sync()
	s := startedScheduler(t, b)
	b.labels["new"], b.added, b.failing = []string{"INBOX"}, []string{"new"}, "new"
	if err := s.SyncNow(context.Background(), "g"); err == nil {
		t.Error("a failed sync was reported as done")
	}
	// The failure is not taken for a fresh sync: the next press tries again.
	b.failing = ""
	if err := s.SyncNow(context.Background(), "g"); err != nil {
		t.Errorf("second try: %v", err)
	}
	if err := s.SyncNow(context.Background(), "unknown"); err == nil {
		t.Error("an unknown account was synced")
	}
	b.asked = func(string) { time.Sleep(100 * time.Millisecond) }
	s.syncingMu.Lock()
	delete(s.lastSync, "g")
	s.syncingMu.Unlock()
	short, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := s.SyncNow(short, "g"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a slow sync: %v", err)
	}
	s.Stop()
	if err := s.SyncNow(context.Background(), "g"); err == nil {
		t.Error("synced after the end")
	}
}
