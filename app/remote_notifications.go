package app

import (
	"context"
	"strings"
	"sync"
	"time"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/logging"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/notification"
	"github.com/ollisulopuisto/postilaatikko/internal/settings"
	"github.com/ollisulopuisto/postilaatikko/internal/views"
)

// With the mailbox on another computer nothing syncs here, so the sync loop's
// notifications never fired. The helper says which folder changed; what is new
// there is read from it.

const (
	remoteNotifyThreads = 20 // newest unread threads looked at per change
	remoteNotifyHeaders = 10 // messages read per change
)

type remoteInbox struct{ folderID, accountName string }

// remoteMailSource is what the notifier reads from the helper.
type remoteMailSource interface {
	inboxes(ctx context.Context) (map[string]remoteInbox, error)
	unread(ctx context.Context, accountID, folderID string) ([]*message.Conversation, error)
	header(ctx context.Context, accountID, messageID string) (*message.Message, error)
}

type remoteMailNotifier struct {
	source remoteMailSource
	prefs  func() (settings.SmartNotificationSettings, error)
	show   func(notification.Notification)
	since  time.Time // older mail is not news: a backfill, or read elsewhere

	mu      sync.Mutex
	known   map[string]remoteInbox
	handled map[string]bool
}

// changed looks for new mail after a change. An empty account means every inbox.
func (n *remoteMailNotifier) changed(ctx context.Context, accountID, folderID string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	log := logging.WithComponent("app.notify")
	prefs, err := n.prefs()
	if err != nil {
		log.Warn().Err(err).Msg("Could not load notification preferences; notifying about every sender")
		prefs = settings.SmartNotificationSettings{Enabled: true}
	}
	if _, ok := n.known[accountID]; !ok {
		known, err := n.source.inboxes(ctx)
		if err != nil {
			log.Debug().Err(err).Msg("Could not read the inboxes for notifications")
			return
		}
		n.known = known
	}
	for id, inbox := range n.known {
		if accountID != "" && (id != accountID || folderID != "" && folderID != inbox.folderID) {
			continue
		}
		fresh := n.fresh(ctx, id, inbox)
		if !prefs.Enabled {
			continue // seen, so switching notifications on does not bring them back
		}
		allowed := fresh[:0]
		for _, msg := range fresh {
			if prefs.ShouldNotify(msg.FromEmail) {
				allowed = append(allowed, msg)
			}
		}
		if len(allowed) > 0 {
			n.show(newMailNotification(id, inbox, allowed))
		}
	}
}

// fresh returns the unread messages that arrived since the last look.
func (n *remoteMailNotifier) fresh(ctx context.Context, accountID string, inbox remoteInbox) []*message.Message {
	threads, err := n.source.unread(ctx, accountID, inbox.folderID)
	if err != nil {
		return nil
	}
	var fresh []*message.Message
	read := 0
	for _, thread := range threads {
		if thread.LatestDate.Before(n.since) {
			continue
		}
		for _, id := range thread.MessageIDs {
			key := accountID + "\x00" + id
			if n.handled[key] || read >= remoteNotifyHeaders {
				continue
			}
			read++
			msg, err := n.source.header(ctx, accountID, id)
			if err != nil || msg == nil {
				continue // looked at again on the next change
			}
			n.handled[key] = true
			if !msg.IsRead && !msg.Date.Before(n.since) {
				msg.ThreadID = thread.ThreadID
				fresh = append(fresh, msg)
			}
		}
	}
	return fresh
}

// newMailNotification needs no words of its own, so it needs no translation.
func newMailNotification(accountID string, inbox remoteInbox, messages []*message.Message) notification.Notification {
	sender := func(msg *message.Message) string {
		if name := strings.TrimSpace(msg.FromName); name != "" {
			return shownSender(name, msg.FromEmail)
		}
		return msg.FromEmail
	}
	note := notification.Notification{Icon: "mail-unread", Data: notification.NotificationData{AccountID: accountID, FolderID: inbox.folderID, ThreadID: messages[0].ThreadID}}
	if len(messages) == 1 {
		note.Title, note.Body = sender(messages[0]), messages[0].Subject
		return note
	}
	note.Title = inbox.accountName
	names, seen := []string{}, map[string]bool{}
	for _, msg := range messages {
		if name := sender(msg); !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	note.Body = strings.Join(names, ", ")
	return note
}

type helperMailSource struct{ service *mailboxServiceConnector }

func (s helperMailSource) inboxes(ctx context.Context) (map[string]remoteInbox, error) {
	client, err := s.service.getClient()
	if err != nil {
		return nil, err
	}
	accounts, err := client.GetAccounts(ctx)
	if err != nil {
		return nil, err
	}
	found := map[string]remoteInbox{}
	for _, acc := range accounts {
		if !acc.Enabled {
			continue
		}
		folders, err := client.GetFolders(ctx, acc.ID)
		if err != nil {
			return nil, err
		}
		for _, f := range folders {
			if f.Type == "inbox" {
				found[acc.ID] = remoteInbox{folderID: f.ID, accountName: acc.Name}
				break
			}
		}
	}
	return found, nil
}

func (s helperMailSource) unread(ctx context.Context, accountID, folderID string) ([]*message.Conversation, error) {
	page, err := s.service.listConversations(ctx, v1.ConversationListRequest{
		Scope:     v1.Scope{Kind: views.ScopeFolder, AccountID: accountID, FolderID: folderID},
		SortOrder: "newest", Filter: "unread", Page: v1.PageRequest{Limit: remoteNotifyThreads},
	})
	if err != nil {
		return nil, err
	}
	return page.Items, nil
}

func (s helperMailSource) header(ctx context.Context, accountID, messageID string) (*message.Message, error) {
	client, err := s.service.getClient()
	if err != nil {
		return nil, err
	}
	return client.GetMessage(ctx, accountID, messageID)
}

// newRemoteMailNotifier notifies about mail that arrives from now on.
func (a *App) newRemoteMailNotifier() *remoteMailNotifier {
	return &remoteMailNotifier{
		source: helperMailSource{a.mailboxService}, prefs: a.settingsStore.GetSmartNotificationSettings,
		since: time.Now(), handled: map[string]bool{},
		show: func(note notification.Notification) {
			if a.notifier == nil {
				return
			}
			if _, err := a.notifier.Show(note); err != nil {
				log := logging.WithComponent("app.notify")
				log.Debug().Err(err).Msg("Failed to send notification")
			}
		},
	}
}
