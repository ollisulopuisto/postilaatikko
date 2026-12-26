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
	// Mail that comes right after is found by the next press.
	b.labels["newer"], b.added = []string{"INBOX"}, []string{"newer"}
	if err := s.SyncNow(context.Background(), "g"); err != nil {
		t.Fatal(err)
	}
	if got := b.announced(); !slices.Contains(got, "newer in inbox") {
		t.Errorf("after the second refresh: %v", got)
	}
}

// Many windows and quick presses share a sync. One that was already on its way
// may have passed the new mail, so those who came later share the next one.
func TestSyncNowSharesASync(t *testing.T) {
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
	shared := syncs.Load()
	if shared > 2 {
		t.Errorf("%d syncs for five presses at once", shared)
	}
	if err := s.SyncNow(context.Background(), "g"); err != nil || syncs.Load() != shared+1 {
		t.Errorf("a later press: %d syncs after %d, error %v", syncs.Load(), shared, err)
	}

	// The sync that new mail starts by itself looks at the inbox only.
	inboxOnly := make(chan struct{})
	var once gosync.Once
	syncs.Store(0)
	b.asked = func(path string) {
		switch path {
		case "/messages": // the inbox's newest page
			once.Do(func() { close(inboxOnly); time.Sleep(50 * time.Millisecond) })
		case "/history": // the changes of the whole account
			syncs.Add(1)
		}
	}
	wg.Go(func() {
		if _, err := s.SyncAccountInboxBlocking("g"); err != nil {
			t.Error(err)
		}
	})
	<-inboxOnly
	if err := s.SyncNow(context.Background(), "g"); err != nil || syncs.Load() != 1 {
		t.Errorf("asked during the inbox's own sync: %d syncs of the account, error %v; want one", syncs.Load(), err)
	}
	wg.Wait()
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
