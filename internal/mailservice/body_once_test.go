package mailservice

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	mailSync "github.com/ollisulopuisto/postilaatikko/internal/sync"
)

// A mail opened while its text is being downloaded ahead waits for that
// download. When the first one gives up, the second does its own.
func TestATextIsDownloadedOnceAtATime(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO accounts(id,name,email,imap_host,smtp_host,username,auth_type) VALUES('g','G','g@example.test','imap.gmail.com','s','u','oauth2');
		INSERT INTO folders(id,account_id,name,path,folder_type) VALUES('in','g','Inbox','INBOX','inbox')`); err != nil {
		t.Fatal(err)
	}
	var downloads atomic.Int32
	started, answer := make(chan struct{}, 10), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		downloads.Add(1)
		started <- struct{}{}
		select {
		case <-answer:
		case <-r.Context().Done():
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"payload": map[string]any{"mimeType": "text/plain",
			"body": map[string]any{"data": base64.RawURLEncoding.EncodeToString([]byte("Moi"))}}})
	}))
	defer server.Close()
	messages := message.NewStore(db)
	engine := mailSync.NewEngine(nil, account.NewStore(db), folder.NewStore(db), messages, message.NewAttachmentStore(db))
	engine.SetGmailTokenSource(func(context.Context, string, bool) (string, error) { return "token", nil })
	engine.SetGmailClientFactory(func(source gmail.TokenSource) *gmail.Client {
		client := gmail.NewClient(source)
		client.BaseURL = server.URL
		return client
	})
	service := New(Options{Messages: messages, Sync: engine})
	store := func(id string) string {
		m := &message.Message{AccountID: "g", FolderID: "in", MessageID: "<" + id + ">", ThreadID: "gmail:g:" + id, Date: time.Now()}
		if err := messages.UpsertGmail(m, id); err != nil {
			t.Fatal(err)
		}
		return m.ID
	}

	first, waiting := store("one"), sync.WaitGroup{}
	for range 3 {
		waiting.Add(1)
		go func() {
			defer waiting.Done()
			if m, err := service.FetchMessageBody(context.Background(), "g", first); err != nil || m.BodyText != "Moi" {
				t.Errorf("%+v %v", m, err)
			}
		}()
	}
	<-started
	time.Sleep(100 * time.Millisecond) // for the others to ask
	close(answer)
	waiting.Wait()
	if got := downloads.Load(); got != 1 {
		t.Errorf("%d downloads of one text", got)
	}

	answer = make(chan struct{})
	second := store("two")
	ctx, giveUp := context.WithCancel(context.Background())
	gaveUp := make(chan error, 1)
	go func() {
		_, err := service.FetchMessageBody(ctx, "g", second)
		gaveUp <- err
	}()
	<-started
	opened := make(chan error, 1)
	go func() {
		_, err := service.FetchMessageBody(context.Background(), "g", second)
		opened <- err
	}()
	time.Sleep(100 * time.Millisecond)
	giveUp()
	if err := <-gaveUp; !errors.Is(err, context.Canceled) {
		t.Errorf("the one that gave up: %v", err)
	}
	close(answer)
	select {
	case err := <-opened:
		if err != nil {
			t.Errorf("the one that waited: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the one that waited never got the text")
	}
}
