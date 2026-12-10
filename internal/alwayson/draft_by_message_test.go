package alwayson

import (
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// The reader's "Muokkaa luonnosta" passes the thread message's id. A draft
// written elsewhere (Gmail web, another device) only exists as a Drafts-folder
// message on the helper, so GET /v1/drafts/{id} must resolve a message id to
// that draft instead of answering "Draft not found". The thread may also show
// the All Mail copy of the draft, which has to lead to the Drafts copy.
func TestHelperGetDraftResolvesSyncedDraftMessage(t *testing.T) {
	r := missingIdentityRuntime(t)
	r.folders, r.messages = folder.NewStore(r.db), message.NewStore(r.db)
	drafts := &folder.Folder{ID: "f-drafts", AccountID: "a", Name: "Drafts", Path: "[Gmail]/Drafts", Type: folder.TypeDrafts}
	all := &folder.Folder{ID: "f-all", AccountID: "a", Name: "All Mail", Path: "[Gmail]/All Mail", Type: folder.TypeAll}
	for _, f := range []*folder.Folder{drafts, all} {
		if err := r.folders.Create(f); err != nil {
			t.Fatal(err)
		}
	}
	base := message.Message{AccountID: "a", MessageID: "<draft-1@example.com>", Subject: "Re: Yhteistyö",
		FromName: "Olli", FromEmail: "me@example.com", ToList: `[{"name":"","address":"rcpt@example.net"}]`,
		BodyText: "Terve!", BodyHTML: "<p>Terve!</p>", BodyFetched: true, InReplyTo: "<orig@example.net>"}
	inDrafts, inAll := base, base
	inDrafts.ID, inDrafts.FolderID, inDrafts.UID = "m-drafts", drafts.ID, 7
	inAll.ID, inAll.FolderID, inAll.UID = "m-all", all.ID, 99
	for _, m := range []*message.Message{&inDrafts, &inAll} {
		if err := r.messages.Create(m); err != nil {
			t.Fatal(err)
		}
	}

	for _, ref := range []string{"m-drafts", "m-all"} {
		got, err := r.GetDraft(ref, "a")
		if err != nil {
			t.Fatalf("%s: %v", ref, err)
		}
		if got == nil || got.Message.Subject != "Re: Yhteistyö" || got.Message.TextBody != "Terve!" || got.Message.InReplyTo != "<orig@example.net>" {
			t.Fatalf("%s: want the synced draft, got %+v", ref, got)
		}
	}
	list, err := r.ListDrafts("a")
	if err != nil || len(list) != 1 {
		t.Fatalf("opening twice must adopt the draft once, got %d (%v)", len(list), err)
	}
	if got, _ := r.GetDraft("m-drafts", "b"); got != nil {
		t.Fatalf("another account must not see it")
	}
}
