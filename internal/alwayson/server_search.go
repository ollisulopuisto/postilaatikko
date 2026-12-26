package alwayson

import (
	"context"
	"time"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	mailSync "github.com/ollisulopuisto/postilaatikko/internal/sync"
)

// mailServerWait ends before the API's own time for writing an answer does, so
// that the app is told what was slow.
const mailServerWait = 25 * time.Second

func (o *mailboxReadOperations) SearchMailServer(ctx context.Context, req v1.ServerSearchRequest) (*mailSync.IMAPSearchResponse, error) {
	ctx, stop := context.WithTimeout(gmail.WithForeground(ctx), mailServerWait)
	defer stop()
	return o.runtime.syncEngine.SearchServer(ctx, req.AccountID, req.FolderID, req.Query, req.Limit)
}

func (o *mailboxReadOperations) FetchFromMailServer(ctx context.Context, req v1.ServerMessageRequest) (*message.Message, error) {
	ctx, stop := context.WithTimeout(gmail.WithForeground(ctx), mailServerWait)
	defer stop()
	return o.runtime.syncEngine.FetchServerMessage(ctx, req.AccountID, req.FolderID, req.UID)
}
