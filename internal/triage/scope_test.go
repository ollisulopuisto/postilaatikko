package triage

import (
	"path/filepath"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
)

func TestDefaultTriageScopeExcludesSystemMappingsHiddenAndDisabled(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "scope.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.Migrate(); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO accounts(id,name,email,imap_host,smtp_host,username,enabled,archive_folder_path) VALUES('a','A','a@example.test','imap','smtp','a',1,'Old'),('b','B','b@example.test','imap','smtp','b',1,''),('off','Off','off@example.test','imap','smtp','off',0,'')`,
		`INSERT INTO folders(id,account_id,name,path,folder_type,hidden,parent_id) VALUES('inbox','a','Inbox','INBOX','inbox',0,NULL),('work','b','Work','Work','folder',0,NULL),('mapped','a','Old','Old','folder',0,NULL),('archive','a','Archive','Archive','archive',0,NULL),('spam','a','Spam','Spam','spam',0,NULL),('sent','a','Sent','Sent','sent',0,NULL),('drafts','a','Drafts','Drafts','drafts',0,NULL),('trash','a','Trash','Trash','trash',0,NULL),('all','a','All Mail','All Mail','all',0,NULL),('hidden','a','Hidden','Hidden','folder',1,NULL),('child','a','Child','Hidden/Child','folder',0,'hidden'),('disabled','off','Inbox','INBOX','inbox',0,NULL)`,
	} {
		if _, err = db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	items, err := FolderScope(account.NewStore(db), folder.NewStore(db), ScopeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, item := range items {
		got[item.ID] = true
	}
	if len(got) != 2 || !got["inbox"] || !got["work"] {
		t.Fatalf("scope=%v", got)
	}
}

// Scope presets (#448): one account only, and "Ilman ilmoituksia" leaves out
// the folders the owner marked as notifications, without hiding them.
func TestFolderScopeOptionsLimitAccountAndLeaveOutNotificationFolders(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "scope.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.Migrate(); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO accounts(id,name,email,imap_host,smtp_host,username,enabled) VALUES('own','Own','own@example.test','imap','smtp','own',1),('work','Work','work@example.test','imap','smtp','work',1)`,
		`INSERT INTO folders(id,account_id,name,path,folder_type,hidden,parent_id) VALUES('own-inbox','own','Inbox','INBOX','inbox',0,NULL),('own-news','own','News','News','folder',0,NULL),('work-inbox','work','Inbox','INBOX','inbox',0,NULL),('work-github','work','GitHub','GitHub','folder',0,NULL),('work-ci','work','CI','GitHub/CI','folder',0,'work-github')`,
	} {
		if _, err = db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	folders := folder.NewStore(db)
	if err := folders.SetNotificationFolders("work", []string{"work-github"}, true); err != nil {
		t.Fatal(err)
	}
	if err := folders.SetNotificationFolders("own", []string{"own-news"}, true); err != nil {
		t.Fatal(err)
	}
	ids := func(opts ScopeOptions) map[string]bool {
		items, err := FolderScope(account.NewStore(db), folders, opts)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for _, item := range items {
			got[item.ID] = true
		}
		return got
	}
	if got := ids(ScopeOptions{}); len(got) != 5 {
		t.Fatalf("all: %v", got)
	}
	// A notification folder's subfolders count as notifications too.
	if got := ids(ScopeOptions{Quiet: true}); len(got) != 2 || !got["own-inbox"] || !got["work-inbox"] {
		t.Fatalf("quiet: %v", got)
	}
	if got := ids(ScopeOptions{AccountID: "work"}); len(got) != 3 || got["own-inbox"] {
		t.Fatalf("work: %v", got)
	}
	if got := ids(ScopeOptions{AccountID: "work", Quiet: true}); len(got) != 1 || !got["work-inbox"] {
		t.Fatalf("work quiet: %v", got)
	}
	if err := folders.SetNotificationFolders("work", []string{"work-github"}, false); err != nil {
		t.Fatal(err)
	}
	if got := ids(ScopeOptions{AccountID: "work", Quiet: true}); len(got) != 3 {
		t.Fatalf("unmarked: %v", got)
	}
}

func TestParseScopeType(t *testing.T) {
	cases := []struct {
		in   string
		opts ScopeOptions
		ok   bool
	}{
		{"triage", ScopeOptions{}, true},
		{"triage:quiet", ScopeOptions{Quiet: true}, true},
		{"triage@acc-1", ScopeOptions{AccountID: "acc-1"}, true},
		{"triage@acc-1:quiet", ScopeOptions{AccountID: "acc-1", Quiet: true}, true},
		{"inbox", ScopeOptions{}, false},
		{"triage@", ScopeOptions{}, false},
		{"triage:loud", ScopeOptions{}, false},
		{"triagex", ScopeOptions{}, false},
	}
	for _, c := range cases {
		opts, ok := ParseScopeType(c.in)
		if ok != c.ok || opts != c.opts {
			t.Fatalf("ParseScopeType(%q) = %+v, %v; want %+v, %v", c.in, opts, ok, c.opts, c.ok)
		}
	}
}
