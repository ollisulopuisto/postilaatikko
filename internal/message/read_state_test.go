package message

import (
	"slices"
	"testing"
	"time"
)

// "Mark all as read" in a label is about every mail the label's list shows,
// also one whose row is in the inbox.
func TestIDsByReadStateFollowsTheFolderList(t *testing.T) {
	s, account, inbox := newBodyFailedTestStore(t)
	for _, f := range [][2]string{{"news", "folder"}, {"all", "all"}} {
		if _, err := s.db.Exec(`INSERT INTO folders (id, account_id, name, path, folder_type) VALUES (?, ?, ?, ?, ?)`, f[0], account, f[0], f[0], f[1]); err != nil {
			t.Fatal(err)
		}
	}
	for i, m := range []Message{
		{ID: "old", FolderID: "news"}, {ID: "both", FolderID: inbox}, {ID: "seen", FolderID: inbox, IsRead: true},
		{ID: "own", FolderID: "news"}, {ID: "other", FolderID: inbox},
	} {
		m.AccountID, m.UID, m.MessageID, m.ThreadID = account, uint32(i+1), "<"+m.ID+"@x>", m.ID
		m.Date = time.Date(2026, 12, 1+i, 6, 0, 0, 0, time.UTC)
		if err := s.Create(&m); err != nil {
			t.Fatal(err)
		}
	}
	check := func(when, folder string, isRead bool, want ...string) {
		t.Helper()
		if got, err := s.IDsByReadState(folder, isRead); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s, %s read=%t: %v (%v), want %v", when, folder, isRead, got, err, want)
		}
	}
	check("before", "news", false, "own", "old")
	check("before", inbox, true, "seen")
	check("before", "all", false)

	collapseRefs(t, s)
	for _, ref := range [][2]string{{"news", "old"}, {"news", "both"}, {"news", "seen"}, {"news", "own"}, {inbox, "both"}, {inbox, "seen"}, {inbox, "other"}} {
		if _, err := s.db.Exec(`INSERT INTO gmail_message_refs(account_id,folder_id,provider_id,message_id) VALUES(?,?,?,?)`, account, ref[0], "p-"+ref[1], ref[1]); err != nil {
			t.Fatal(err)
		}
	}
	check("after", "news", false, "own", "both", "old")
	check("after", "news", true, "seen")
	check("after", inbox, false, "other", "both")
}

func TestHeadersByIDsLeaveTheTextsOut(t *testing.T) {
	s, account, inbox := newBodyFailedTestStore(t)
	m := &Message{ID: "m", AccountID: account, FolderID: inbox, UID: 7, MessageID: "<m@x>", ThreadID: "t", Subject: "Hei", IsStarred: true, BodyText: "text", BodyHTML: "<p>text</p>", BodyFetched: true, Date: time.Now()}
	if err := s.Create(m); err != nil {
		t.Fatal(err)
	}
	full, err := s.GetByIDs([]string{"m"})
	if err != nil || len(full) != 1 || full[0].BodyText != "text" || full[0].BodyHTML != "<p>text</p>" {
		t.Fatalf("whole message: %+v %v", full, err)
	}
	got, err := s.GetHeadersByIDs([]string{"m"})
	if err != nil || len(got) != 1 {
		t.Fatalf("headers: %v %v", got, err)
	}
	full[0].BodyText, full[0].BodyHTML = "", ""
	if *got[0] != *full[0] {
		t.Errorf("headers %+v, want %+v", got[0], full[0])
	}
}
