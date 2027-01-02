package alwayson

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/replylater"
	"github.com/ollisulopuisto/postilaatikko/internal/triage"
)

func readHistory(t *testing.T, db *database.DB, runtime *SyncRuntime) map[string]v1.ActionUndoSummary {
	t.Helper()
	runtime.db, runtime.triage, runtime.replyLater = db, triage.NewStore(db), replylater.NewStore(db)
	mux := http.NewServeMux()
	allow := func(http.ResponseWriter, *http.Request, v1.Capability) bool { return true }
	v1.MountActionUndoRoutes(mux, newActionReceiptLedger(db), &mailboxActionOperations{runtime: runtime}, nil, allow)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/v1/undo/history", nil))
	if w.Code != 200 {
		t.Fatalf("history status %d: %s", w.Code, w.Body)
	}
	var page v1.Response[[]v1.ActionUndoSummary]
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	byID := map[string]v1.ActionUndoSummary{}
	for _, item := range page.Data {
		byID[item.OperationID] = item
	}
	return byID
}

// recordAction stores one finished operation on msg-a, undoable when the mail is as expected.
func recordAction(t *testing.T, db *database.DB, id string, action v1.ActionKind, expectedFolder string, expectedRead bool) {
	t.Helper()
	ctx, ledger := context.Background(), newActionReceiptLedger(db)
	payload, err := json.Marshal(mailboxActionUndoSnapshot{Action: action, Entries: []mailboxActionUndoSnapshotEntry{{
		AccountID: "acc", MessageID: "msg-a", FolderID: "inbox", ExpectedAccountID: "acc", ExpectedFolderID: expectedFolder, ExpectedIsRead: expectedRead,
	}}})
	if err != nil {
		t.Fatal(err)
	}
	affected := []v1.AffectedMessageRef{{AccountID: "acc", MessageID: "msg-a", FolderID: "inbox"}}
	groups := []v1.ActionProviderGroup{{ID: "g", AccountID: "acc", SourceFolderID: "inbox", DestinationFolderID: expectedFolder, MessageIDs: []string{"msg-a"}, UndoPayload: payload}}
	if _, _, err := ledger.ReserveActionGroups(ctx, "key-"+id, "req-"+id, id, action, 1, affected, groups); err != nil {
		t.Fatal(err)
	}
	response, err := json.Marshal(v1.ActionResponse{Receipt: v1.OperationReceipt{OperationID: id, State: v1.OperationSent}, UndoAvailable: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := ledger.Complete(ctx, "key-"+id, "req-"+id, action, v1.OperationSent, 200, response, payload); err != nil {
		t.Fatal(err)
	}
}

func TestHistoryNamesTheMailAndTellsWhatUndoWouldRefuse(t *testing.T) {
	db, runtime, _ := newCachedVirtualFolderTestRuntime(t)
	defer db.Close()
	exec := func(query string) {
		t.Helper()
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO folders(id,account_id,name,path,folder_type) VALUES ('work','acc','Work','Work','folder')`)
	exec(`UPDATE messages SET from_name='Aino', is_read=1 WHERE id='msg-a'`)
	recordAction(t, db, "read", v1.ActionMarkRead, "inbox", true)
	exec(`UPDATE messages SET folder_id='work' WHERE id='msg-a'`)
	recordAction(t, db, "moved", v1.ActionMove, "work", true)

	history := readHistory(t, db, runtime)
	moved, read := history["moved"], history["read"]
	if len(moved.Mails) != 1 || moved.Mails[0] != (v1.ActionHistoryMail{Subject: "A", From: "Aino"}) {
		t.Fatalf("the history does not name the mail: %+v", moved)
	}
	if moved.Destination != "Work" {
		t.Fatalf("destination = %q", moved.Destination)
	}
	if !moved.UndoAvailable || moved.Blocked != "" {
		t.Fatalf("the newest action can be undone: %+v", moved)
	}
	if read.UndoAvailable || read.Blocked != v1.UndoBlockedChanged {
		t.Fatalf("the mail has moved since, so Undo would refuse: %+v", read)
	}

	// Undoing the move makes the older one fit again.
	exec(`UPDATE messages SET folder_id='inbox' WHERE id='msg-a'`)
	if read := readHistory(t, db, runtime)["read"]; !read.UndoAvailable || read.Blocked != "" {
		t.Fatalf("the older action fits again: %+v", read)
	}

	// What has expired stays in the history, with its mail.
	exec(`UPDATE mail_action_operations SET undo_expires_at=datetime('now','-1 minute')`)
	if moved := readHistory(t, db, runtime)["moved"]; moved.UndoState != "expired" || moved.UndoAvailable || len(moved.Mails) != 1 {
		t.Fatalf("expired: %+v", moved)
	}
	// A mail that is gone is not named, and the history still opens.
	exec(`DELETE FROM messages WHERE id='msg-a'`)
	if moved := readHistory(t, db, runtime)["moved"]; len(moved.Mails) != 0 || moved.MessageCount != 1 {
		t.Fatalf("gone: %+v", moved)
	}
}

func TestHistoryTellsWhenTheQueueHasChangedSince(t *testing.T) {
	db, runtime, _ := newCachedVirtualFolderTestRuntime(t)
	defer db.Close()
	runtime.db, runtime.triage, runtime.replyLater = db, triage.NewStore(db), replylater.NewStore(db)
	ledger := newActionReceiptLedger(db)
	mux := http.NewServeMux()
	v1.NewTriageMutationsHandler(runtime, ledger, nil).MountRoutes(mux, func(http.ResponseWriter, *http.Request, v1.Capability) bool { return true })
	later := func(key string, on bool) string {
		body, err := json.Marshal(map[string]any{"ref": map[string]string{"accountId": "acc", "conversationId": "thread-a"}, "inQueue": on})
		if err != nil {
			t.Fatal(err)
		}
		return postLater(t, mux, key, body)
	}
	added := later("one", true)
	if item := readHistory(t, db, runtime)[added]; !item.UndoAvailable || len(item.Mails) != 1 || item.Mails[0].Subject != "A" {
		t.Fatalf("just added: %+v", item)
	}
	removed := later("two", false)
	history := readHistory(t, db, runtime)
	if item := history[added]; item.UndoAvailable || item.Blocked != v1.UndoBlockedChanged {
		t.Fatalf("taken out of the queue since: %+v", item)
	}
	if !history[removed].UndoAvailable {
		t.Fatalf("the newest can be undone: %+v", history[removed])
	}
}

func postLater(t *testing.T, mux *http.ServeMux, key string, body []byte) string {
	t.Helper()
	req := httptest.NewRequest("POST", "/v1/triage/later/mutations", bytes.NewReader(body))
	req.Header.Set("Idempotency-Key", key)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	var response v1.Response[v1.TriageMutationResponse]
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || w.Code != 200 {
		t.Fatalf("later status %d: %s", w.Code, w.Body)
	}
	return response.Data.Receipt.OperationID
}
