package app

import (
	"context"
	"testing"
	"time"

	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	"github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// A helper that answers "queued" has accepted the action and finishes it in
// the background; the desktop treats it as done, not as a failure.
func TestArchiveAndMarkReadAcceptsQueuedReceipt(t *testing.T) {
	db := openMailboxMutationTestDB(t)
	for _, statement := range []string{
		`INSERT INTO accounts(id,name,email,imap_host,smtp_host,username,enabled) VALUES ('a','A','a@example.com','imap','smtp','a',1)`,
		`INSERT INTO folders(id,account_id,name,path,folder_type) VALUES ('f','a','Inbox','INBOX','inbox')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	messages := message.NewStore(db)
	if err := messages.Create(&message.Message{ID: "m1", AccountID: "a", FolderID: "f", UID: 1, ThreadID: "m1", Date: time.Now()}); err != nil {
		t.Fatal(err)
	}
	connector := &mailboxServiceConnector{
		client: automationclient.New(automationclient.Config{Endpoint: mailboxServiceEndpoint, Token: "test"}),
		statusFunc: func(context.Context) MailboxServiceStatus {
			return MailboxServiceStatus{Connected: true, WriteAuthorized: true}
		},
		mutateActionFunc: func(context.Context, v1.ActionRequest, string) (*v1.ActionResponse, error) {
			return &v1.ActionResponse{Receipt: v1.OperationReceipt{OperationID: "op-q", State: v1.OperationQueued}, MessageIDs: []string{"m1"}}, nil
		},
	}
	a := &App{ctx: context.Background(), messageStore: messages, folderStore: folder.NewStore(db), mailboxService: connector, runtimeEventEmitter: func(string, ...interface{}) {}}
	result, err := a.ArchiveAndMarkReadWithUndo([]string{"m1"})
	if err != nil {
		t.Fatalf("queued archive reported as failure: %v", err)
	}
	if result.OperationID != "op-q" {
		t.Fatalf("operation id = %q", result.OperationID)
	}
}
