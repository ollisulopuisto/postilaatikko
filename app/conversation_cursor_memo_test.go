package app

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/views"
)

// fakeKeysetList serves 200 conversations with k1:<n> keyset cursors and
// records the cursor each request started from.
type fakeKeysetList struct {
	requested    []string
	rejectKeyset bool
}

func (f *fakeKeysetList) fetch(req v1.ConversationListRequest) (*v1.ConversationListPage, error) {
	f.requested = append(f.requested, req.Page.Cursor)
	start := 0
	switch {
	case req.Page.Cursor == "":
	case strings.HasPrefix(req.Page.Cursor, message.KeysetCursorPrefix):
		if f.rejectKeyset {
			return nil, errors.New("api error (invalid_request): invalid keyset cursor")
		}
		start, _ = strconv.Atoi(strings.TrimPrefix(req.Page.Cursor, message.KeysetCursorPrefix))
	default:
		start, _ = strconv.Atoi(req.Page.Cursor)
	}
	end := min(start+req.Page.Limit, 200)
	page := &v1.ConversationListPage{Complete: end >= 200}
	for i := start; i < end; i++ {
		page.Items = append(page.Items, &message.Conversation{ThreadID: fmt.Sprint(i)})
	}
	if !page.Complete {
		page.NextCursor = fmt.Sprintf("%s%d", message.KeysetCursorPrefix, end)
	}
	return page, nil
}

// "Load more" asked for offset 50 and the helper rebuilt the whole folder to
// skip 50 rows (727 ms at offset 100 on the owner's All Mail, versus 13-30 ms
// for keyset pages). A window that starts where the previous one ended now
// continues from the remembered keyset cursor.
func TestLoadMoreContinuesFromKeysetCursor(t *testing.T) {
	memo := newConversationCursorMemo()
	list := &fakeKeysetList{}
	scope := views.Scope{Kind: views.ScopeFolder, AccountID: "a", FolderID: "all"}
	first, err := pageConversationWindow(list.fetch, scope, 0, 50, "newest", "", memo)
	if err != nil || len(first) != 50 {
		t.Fatalf("first window: %d %v", len(first), err)
	}
	more, err := pageConversationWindow(list.fetch, scope, 50, 50, "newest", "", memo)
	if err != nil || len(more) != 50 || more[0].ThreadID != "50" {
		t.Fatalf("load more: %d %v", len(more), err)
	}
	if got := list.requested[len(list.requested)-1]; got != message.KeysetCursorPrefix+"50" {
		t.Fatalf("load more started from cursor %q, want the keyset cursor", got)
	}
	// A different view never reuses another view's cursor.
	if _, err := pageConversationWindow(list.fetch, scope, 50, 50, "newest", "unread", memo); err != nil {
		t.Fatal(err)
	}
	if got := list.requested[len(list.requested)-1]; got != "50" {
		t.Fatalf("other filter started from %q, want numeric offset", got)
	}
}

func TestRejectedRememberedCursorFallsBackToOffset(t *testing.T) {
	memo := newConversationCursorMemo()
	list := &fakeKeysetList{}
	scope := views.Scope{Kind: views.ScopeFolder, AccountID: "a", FolderID: "all"}
	if _, err := pageConversationWindow(list.fetch, scope, 0, 50, "newest", "", memo); err != nil {
		t.Fatal(err)
	}
	list.rejectKeyset = true
	more, err := pageConversationWindow(list.fetch, scope, 50, 50, "newest", "", memo)
	if err != nil || len(more) != 50 || more[0].ThreadID != "50" {
		t.Fatalf("fallback: %d %v", len(more), err)
	}
}
