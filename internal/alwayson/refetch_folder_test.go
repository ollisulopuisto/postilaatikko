package alwayson

import (
	"context"
	"testing"
)

func TestRefetchFolderForgetsOnlyThatFoldersTexts(t *testing.T) {
	db, ops := deletionStore(t)
	if _, err := db.Exec(`UPDATE folders SET hidden=1 WHERE id='bin';
		INSERT INTO messages(id,account_id,folder_id,uid,body_text,body_fetched) VALUES('m','a','in',1,'text',1),('hidden','a','bin',1,'text',1),('theirs','b','theirs',1,'text',1)`); err != nil {
		t.Fatal(err)
	}
	texts := func() int {
		t.Helper()
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM messages WHERE body_fetched=1 AND body_text='text'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, c := range []struct{ account, folder string }{{"b", "in"}, {"a", "theirs"}, {"a", "bin"}, {"a", "none"}} {
		if _, err := ops.runtime.RefetchFolder(context.Background(), c.account, c.folder); err == nil || texts() != 3 {
			t.Errorf("%s in %s: error %v, %d texts left", c.folder, c.account, err, texts())
		}
	}
	// There is no scheduler here, so only the sync that follows fails.
	_, _ = ops.runtime.RefetchFolder(context.Background(), "a", "in")
	var fetched bool
	if err := db.QueryRow(`SELECT body_fetched FROM messages WHERE id='m'`).Scan(&fetched); err != nil || fetched || texts() != 2 {
		t.Errorf("the folder's text: downloaded %v (%v), %d others left", fetched, err, texts())
	}
}
