package message

import (
	"context"
	"strings"
	"testing"
)

// Downloading a folder again gives up only what the mail server can give back.
func TestForgetTexts(t *testing.T) {
	store, db := setupThreadTestDB(t)
	t.Cleanup(func() { _ = db.Close() })
	if _, err := CollapseGmailCopies(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO folders(id,account_id,name,path,folder_type) VALUES('news','acc-1','News','News','folder')`,
		// The last two are Gmail messages with one row each, under one of their labels.
		`INSERT INTO messages(id,account_id,folder_id,uid,body_text,body_html,snippet,body_fetched) VALUES
			('here','acc-1','news',7,'text','<p>text</p>','preview',1),
			('elsewhere','acc-1','fld-1',7,'text','<p>text</p>','preview',1),
			('just-moved-here','acc-1','news',-5,'text','<p>text</p>','preview',1),
			('labelled','acc-1','fld-1',8,'text','<p>text</p>','preview',1),
			('other-label','acc-1','fld-1',9,'text','<p>text</p>','preview',1)`,
		`INSERT INTO gmail_message_refs(message_id,account_id,folder_id,provider_id) VALUES('labelled','acc-1','fld-1','g1'),('labelled','acc-1','news','g1'),('other-label','acc-1','fld-1','g2')`,
		`INSERT INTO attachments(id,message_id,filename) SELECT 'file of '||id, id, 'a.pdf' FROM messages`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.ForgetTexts("news"); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query(`SELECT m.id, m.body_fetched, COALESCE(m.body_text,'')||COALESCE(m.body_html,''), COALESCE(m.snippet,''), COUNT(a.id) FROM messages m LEFT JOIN attachments a ON a.message_id=m.id GROUP BY m.id ORDER BY m.id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	forgotten, kept := []string{}, []string{}
	for rows.Next() {
		var id, text, preview string
		var fetched bool
		var files int
		if err := rows.Scan(&id, &fetched, &text, &preview, &files); err != nil {
			t.Fatal(err)
		}
		if preview != "preview" {
			t.Errorf("%s has the preview %q in the list", id, preview)
		}
		switch {
		case !fetched && text == "" && files == 0:
			forgotten = append(forgotten, id)
		case fetched && text == "text<p>text</p>" && files == 1:
			kept = append(kept, id)
		default:
			t.Errorf("%s: downloaded %v, text %q, %d attachments", id, fetched, text, files)
		}
	}
	if got := strings.Join(forgotten, " "); got != "here labelled" {
		t.Errorf("forgot %q", got)
	}
	if got := strings.Join(kept, " "); got != "elsewhere just-moved-here other-label" {
		t.Errorf("kept %q", got)
	}
}
