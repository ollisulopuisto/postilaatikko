package app

import (
	"encoding/json"
	"strconv"
	"strings"
	"sync"

	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/views"
)

// conversationCursorMemo remembers, per view, the keyset cursor at which the
// last served window ended. "Load more" asks for the next offset; resuming
// from the cursor reads one page instead of making the helper rebuild the
// whole folder to skip rows (727 ms at offset 100 on a 100k-message All Mail
// versus 13-30 ms per keyset page). Cursors are opaque; the helper validates
// them, and a rejected cursor falls back to the numeric offset.
type conversationCursorMemo struct {
	mu      sync.Mutex
	entries map[string]string
}

const maxConversationCursors = 256

func newConversationCursorMemo() *conversationCursorMemo {
	return &conversationCursorMemo{entries: map[string]string{}}
}

func conversationCursorKey(scope views.Scope, sortOrder, filter string, offset int) string {
	encoded, _ := json.Marshal(scope)
	return string(encoded) + "\x00" + sortOrder + "\x00" + filter + "\x00" + strconv.Itoa(offset)
}

func (m *conversationCursorMemo) get(scope views.Scope, sortOrder, filter string, offset int) string {
	if m == nil {
		return ""
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.entries[conversationCursorKey(scope, sortOrder, filter, offset)]
}

func (m *conversationCursorMemo) put(scope views.Scope, sortOrder, filter string, offset int, cursor string) {
	if m == nil || !strings.HasPrefix(cursor, message.KeysetCursorPrefix) {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.entries) >= maxConversationCursors {
		m.entries = map[string]string{}
	}
	m.entries[conversationCursorKey(scope, sortOrder, filter, offset)] = cursor
}

// conversationCursors returns this App's cursor memo, created on first use.
func (a *App) conversationCursors() *conversationCursorMemo {
	a.cursorMemo.once.Do(func() { a.cursorMemo.memo = newConversationCursorMemo() })
	return a.cursorMemo.memo
}

type cursorMemoHolder struct {
	once sync.Once
	memo *conversationCursorMemo
}
