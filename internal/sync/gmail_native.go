package sync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/ollisulopuisto/postilaatikko/internal/account"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/email"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"mime"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"time"
)

func (e *Engine) GmailClient(ctx context.Context, accountID string) (*gmail.Client, error) {
	if e.gmailTokens == nil {
		return nil, gmail.ErrNotCapable
	}
	acc, err := e.accountStore.Get(accountID)
	if err != nil {
		return nil, err
	}
	if acc == nil || acc.AuthType != account.AuthOAuth2 || !strings.EqualFold(acc.IMAPHost, "imap.gmail.com") {
		return nil, gmail.ErrNotCapable
	}
	if _, err = e.gmailTokens(ctx, accountID, false); err != nil {
		if errors.Is(err, gmail.ErrNotCapable) {
			return nil, gmail.ErrReauthRequired
		}
		return nil, err
	}
	c := gmail.NewClient(func(ctx context.Context, force bool) (string, error) { return e.gmailTokens(ctx, accountID, force) })
	if e.gmailClientFactory != nil {
		c = e.gmailClientFactory(func(ctx context.Context, force bool) (string, error) { return e.gmailTokens(ctx, accountID, force) })
	}

	if e.gmailBaseURL != "" {
		c.BaseURL = e.gmailBaseURL
	}
	if c.BaseURL == gmail.DefaultBaseURL {
		e.gmailBlockMu.Lock()
		if e.gmailBudgets == nil {
			e.gmailBudgets = map[string]*gmail.Budget{}
		}
		if e.gmailBudgets[accountID] == nil {
			e.gmailBudgets[accountID] = gmail.NewBudget()
		}
		c.Budget = e.gmailBudgets[accountID]
		e.gmailBlockMu.Unlock()
	}
	return c, nil
}
func (e *Engine) GmailProviderID(ctx context.Context, c *gmail.Client, m *message.Message) (string, error) {
	id, err := e.messageStore.GmailID(m.AccountID, m.ID)
	if err != nil || id != "" {
		return id, err
	}
	if m.MessageID == "" {
		return "", fmt.Errorf("message has no provider identity")
	}
	id, err = c.FindByRFCMessageID(ctx, m.MessageID)
	if err != nil {
		return "", err
	}
	if err = e.messageStore.BindGmailID(m.AccountID, m.ID, id); err != nil {
		return "", err
	}
	return id, nil
}
func (e *Engine) GmailLabelID(ctx context.Context, c *gmail.Client, f *folder.Folder) (string, error) {
	label, err := e.folderStore.GmailLabel(f.AccountID, f.ID)
	if err != nil || label != "" {
		return label, err
	}
	switch f.Type {
	case folder.TypeInbox:
		return "INBOX", nil
	case folder.TypeSent:
		return "SENT", nil
	case folder.TypeDrafts:
		return "DRAFT", nil
	case folder.TypeTrash:
		return "TRASH", nil
	case folder.TypeSpam:
		return "SPAM", nil
	case folder.TypeStarred:
		return "STARRED", nil
	case folder.TypeAll, folder.TypeArchive:
		return "", nil
	}
	labels, err := c.Labels(ctx)
	if err != nil {
		return "", err
	}
	for _, l := range labels {
		if l.Name == f.Path {
			if err = e.folderStore.SetGmailLabel(f.AccountID, f.ID, l.ID); err != nil {
				return "", err
			}
			return l.ID, nil
		}
	}
	return "", fmt.Errorf("Gmail label not found: %s", f.Path)
}
func (e *Engine) syncGmailFolders(ctx context.Context, accountID string, c *gmail.Client) error {
	labels, err := c.Labels(ctx)
	if err != nil {
		return err
	}
	existing, err := e.folderStore.List(accountID)
	if err != nil {
		return err
	}
	types := map[string]folder.Type{"INBOX": folder.TypeInbox, "SENT": folder.TypeSent, "DRAFT": folder.TypeDrafts, "TRASH": folder.TypeTrash, "SPAM": folder.TypeSpam, "STARRED": folder.TypeStarred}
	for _, label := range labels {
		if label.ID == "UNREAD" || strings.HasPrefix(label.Name, "Postilaatikko/Triage/") {
			continue
		}
		typ := types[label.ID]
		if typ == "" {
			typ = folder.TypeFolder
		}
		var f *folder.Folder
		for _, old := range existing {
			saved, _ := e.folderStore.GmailLabel(accountID, old.ID)
			if saved == label.ID || old.Path == label.Name || (typ != folder.TypeFolder && old.Type == typ) {
				f = old
				break
			}
		}
		if f == nil {
			f = &folder.Folder{AccountID: accountID, Name: label.Name, Path: label.Name, Type: typ, Subscribed: true}
			if err = e.folderStore.Create(f); err != nil {
				return err
			}
		}
		if err = e.folderStore.SetGmailLabel(accountID, f.ID, label.ID); err != nil {
			return err
		}
	}
	current, err := e.folderStore.List(accountID)
	if err != nil {
		return err
	}
	for _, f := range current {
		if i := strings.LastIndex(f.Path, "/"); i > 0 {
			parent, err := e.folderStore.GetByPath(accountID, f.Path[:i])
			if err != nil {
				return err
			}
			if parent != nil && parent.ID != f.ID {
				f.ParentID = parent.ID
				f.Name = f.Path[i+1:]
				if err = e.folderStore.Update(f); err != nil {
					return err
				}
			}
		}
	}

	all, err := e.folderStore.GetByType(accountID, folder.TypeAll)
	if err != nil {
		return err
	}
	if all == nil {
		all, err = e.folderStore.GetByPath(accountID, "[Gmail]/All Mail")
		if err != nil {
			return err
		}
		if all == nil {
			all = &folder.Folder{AccountID: accountID, Name: "All Mail", Path: "[Gmail]/All Mail", Type: folder.TypeAll, Subscribed: true}
			if err = e.folderStore.Create(all); err != nil {
				return err
			}
		}
	}

	return nil
}
func gmailAddresses(value string) string {
	addresses, err := mail.ParseAddressList(value)
	if err != nil {
		return "[]"
	}
	out := make([]message.Address, 0, len(addresses))
	for _, a := range addresses {
		out = append(out, message.Address{Name: email.CleanName(a.Name), Email: a.Address})
	}
	encoded, _ := json.Marshal(out)
	return string(encoded)
}
func (e *Engine) cacheGmailMetadata(accountID, folderID string, items []gmail.Message) ([]*message.Message, error) {
	out := make([]*message.Message, 0, len(items))
	for _, item := range items {
		m := &message.Message{AccountID: accountID, FolderID: folderID, MessageID: item.RFCMessageID, ThreadID: "gmail:" + accountID + ":" + item.ThreadID, InReplyTo: item.InReplyTo, Subject: item.Subject, Date: item.Date, Snippet: item.Snippet, Size: item.Size, ToList: gmailAddresses(item.To), CcList: gmailAddresses(item.Cc), BccList: gmailAddresses(item.Bcc), ReplyTo: item.ReplyTo, IsRead: !slices.Contains(item.LabelIDs, "UNREAD"), IsStarred: slices.Contains(item.LabelIDs, "STARRED"), IsDraft: slices.Contains(item.LabelIDs, "DRAFT")}
		if decoded, err := new(mime.WordDecoder).DecodeHeader(m.Subject); err == nil {
			m.Subject = decoded
		}

		if from, err := mail.ParseAddress(item.From); err == nil {
			m.FromName = email.CleanName(from.Name)
			m.FromEmail = from.Address
		} else {
			m.FromEmail = item.From
		}
		var header strings.Builder
		for name, value := range item.Headers {
			header.WriteString(name + ": " + value + "\r\n")
			if strings.EqualFold(name, "Disposition-Notification-To") {
				m.ReadReceiptTo = value
			}
		}
		header.WriteString("\r\n")
		m.InboxCategory = classifyInboxCategory([]byte(header.String()), m)
		readListHeaders(m, []byte(header.String()))

		refs, _ := json.Marshal(strings.Fields(item.References))
		m.References = string(refs)
		// Background sync gives the write lock to user actions first.
		database.YieldToForeground(context.Background(), backgroundYieldLimit)
		if err := e.messageStore.UpsertGmail(m, item.ID); err != nil {
			return nil, err
		}
		if len(item.Headers) > 0 {
			e.persistListID(m)
		}
		out = append(out, m)
	}
	return out, nil
}
func (e *Engine) syncGmailMessages(ctx context.Context, c *gmail.Client, f *folder.Folder, days int) (resultErr error) {
	defer func() {
		e.recordGmailState(f.AccountID, resultErr)
		if resultErr == nil {
			resultErr = e.folderStore.MarkSynced(f.ID)
		}
	}()
	unlock, err := e.LockGmailAccount(ctx, f.AccountID)
	if err != nil {
		return err
	}
	defer unlock()

	label, err := e.GmailLabelID(ctx, c, f)
	if err != nil {
		return err
	}
	q := ""
	if f.Type == folder.TypeArchive {
		q = "-in:inbox -in:spam -in:trash"
	}
	if days > 0 {
		q += fmt.Sprintf(" after:%d", time.Now().AddDate(0, 0, -days).Unix())
	}
	req := gmail.SearchRequest{Query: strings.TrimSpace(q), Limit: 25}
	if label != "" {
		req.LabelIDs = []string{label}
	}
	// First page refreshes recent headers/flags; history is advanced in bounded
	// pages by the account scheduler, never by downloading message bodies.
	page, err := c.Search(ctx, req)
	if err != nil {
		return err
	}
	items, err := c.Metadata(ctx, page.MessageIDs)
	if err != nil {
		return err
	}
	// The listing can lag behind the labels: a message just moved to Trash is
	// still listed under All Mail. Filing it there again would leave it there,
	// because Gmail reports no further change.
	left := []gmail.Message{}
	items = slices.DeleteFunc(items, func(item gmail.Message) bool {
		if gmailMessageIn(f, label, item.LabelIDs) {
			return false
		}
		left = append(left, item)
		return true
	})
	if err = e.reconcileGmailMemberships(f.AccountID, left); err != nil {
		return err
	}
	prior, err := e.messageStore.GmailFolderMessages(f.AccountID, f.ID)
	if err != nil {
		return err
	}
	arrived, err := e.gmailArrivals(f, items)
	if err != nil {
		return err
	}
	saved, err := e.cacheGmailMetadata(f.AccountID, f.ID, items)
	if err != nil {
		return err
	}
	for index, item := range items {
		if _, existed := prior[item.ID]; !existed && index < len(saved) {
			e.announceNew(saved[index], arrived[item.ID])
		}
	}
	if label != "" {
		counts, err := c.Label(ctx, label)
		if err != nil {
			return err
		}
		return e.folderStore.UpdateCounts(f.ID, counts.MessagesTotal, counts.MessagesUnread)
	}
	return nil
}
func (e *Engine) fetchGmailBody(ctx context.Context, c *gmail.Client, m *message.Message) (*message.Message, error) {
	id, err := e.GmailProviderID(ctx, c, m)
	if err != nil {
		return nil, err
	}
	parsed, err := e.gmailBody(ctx, c, m, id)
	if err != nil {
		return nil, err
	}
	err = e.messageStore.UpdateBodiesBatch([]message.BodyUpdate{{MessageID: m.ID, BodyText: parsed.BodyText, BodyHTML: parsed.BodyHTML, Snippet: mailSnippet(parsed.BodyText, parsed.BodyHTML), HasAttachments: parsed.HasAttachments, SMIMERawBody: parsed.SMIMERawBody, SMIMEEncrypted: parsed.SMIMEEncrypted, PGPRawBody: parsed.PGPRawBody, PGPEncrypted: parsed.PGPEncrypted, Reaction: parsed.Reaction}})
	if err != nil {
		return nil, err
	}
	if e.attachmentStore != nil {
		for _, a := range parsed.Attachments {
			if err = e.attachmentStore.Create(a); err != nil && !strings.Contains(err.Error(), "UNIQUE constraint") {
				return nil, err
			}
		}
	}
	return e.messageStore.Get(m.ID)
}

// CacheGmailResults makes API-only search hits actionable without an IMAP UID.
// It returns one message for each item, up to the first that cannot be stored.
func (e *Engine) CacheGmailResults(ctx context.Context, accountID string, items []gmail.Message, preferredFolders []string) ([]*message.Message, error) {
	folders, err := e.folderStore.List(accountID)
	if err != nil {
		return nil, err
	}
	c, err := e.GmailClient(ctx, accountID)
	if err != nil {
		return nil, err
	}
	labels := map[string]string{}
	remoteLabels, err := c.Labels(ctx)
	if err != nil {
		return nil, err
	}
	saved, _ := e.folderStore.GmailLabels(accountID)
	for _, f := range folders {
		label := saved[f.ID]
		if label == "" {
			for _, r := range remoteLabels {
				if r.Name == f.Path {
					label = r.ID
					break
				}
			}
		}
		if label == "" {
			label = map[folder.Type]string{folder.TypeInbox: "INBOX", folder.TypeSent: "SENT", folder.TypeDrafts: "DRAFT", folder.TypeTrash: "TRASH", folder.TypeSpam: "SPAM", folder.TypeStarred: "STARRED"}[f.Type]
		}
		labels[f.ID] = label
	}

	var out []*message.Message
	for _, item := range items {
		places := gmailPlaces(item.LabelIDs)
		var target *folder.Folder
		for _, id := range preferredFolders {
			for _, f := range folders {
				if f.ID == id && (slices.Contains(places, labels[id]) || f.Type == folder.TypeAll || f.Type == folder.TypeArchive) {
					target = f
					break
				}
			}
			if target != nil {
				break
			}
		}
		if target == nil {
			for _, f := range folders {
				if label := labels[f.ID]; label != "" && slices.Contains(places, label) {
					target = f
					break
				}
			}
		}
		if target == nil {
			target, err = e.folderStore.GetByType(accountID, folder.TypeAll)
			if err == nil && target == nil {
				target, err = e.folderStore.GetByPath(accountID, "[Gmail]/All Mail")
			}
			if err != nil {
				return nil, err
			}
			if target == nil {
				target = &folder.Folder{AccountID: accountID, Name: "All Mail", Path: "[Gmail]/All Mail", Type: folder.TypeAll}
				if err = e.folderStore.Create(target); err != nil {
					return nil, err
				}
			}
		}
		saved, err := e.cacheGmailMetadata(accountID, target.ID, []gmail.Message{item})
		if err != nil {
			return out, err
		}
		for _, f := range folders {
			if f.ID != target.ID && labels[f.ID] != "" && slices.Contains(places, labels[f.ID]) {
				if _, err = e.cacheGmailMetadata(accountID, f.ID, []gmail.Message{item}); err != nil {
					return append(out, saved...), err
				}
			}
		}
		out = append(out, saved...)
	}
	return out, nil
}

// SyncGmailAccount advances bounded account-wide header pages and Gmail history.
// A message carrying several labels is downloaded once, then projected locally.
func (e *Engine) SyncGmailAccount(ctx context.Context, accountID string) ([]string, error) {
	c, err := e.GmailClient(ctx, accountID)
	if err != nil {
		return nil, err
	}
	unlock, err := e.folderLocks.lock(ctx, "gmail-account:"+accountID)
	if err != nil {
		return nil, err
	}
	defer func() {
		if unlock != nil {
			unlock()
		}
	}()
	history, hpage, backfill, err := e.folderStore.GmailSyncCursor(accountID)
	if err != nil {
		return nil, err
	}
	if history == "" {
		history, err = c.ProfileHistoryID(ctx)
		if err != nil {
			return nil, err
		}
	}
	req := gmail.SearchRequest{Limit: 25, IncludeSpamTrash: true}
	if backfill != "!done" {
		req.PageToken = backfill
	}
	if backfill != "!done" {
		page, err := c.Search(ctx, req)
		if err != nil {
			return nil, err
		}
		headers, err := c.Metadata(ctx, page.MessageIDs)
		if err != nil {
			return nil, err
		}
		if _, err = e.CacheGmailResults(ctx, accountID, headers, nil); err != nil {
			return nil, err
		}
		if err = e.reconcileGmailMemberships(accountID, headers); err != nil {
			return nil, err
		}
		backfill = page.NextPageToken
		if backfill == "" {
			backfill = "!done"
		}
	}
	changes, err := c.History(ctx, history, hpage)
	if errors.Is(err, gmail.ErrNotFound) {
		// Gmail keeps its change log for about a week. Start again from now, and
		// go through the headers from the newest for what changed meanwhile.
		unlock() // the listing takes a while, and what the user does goes first
		unlock = nil
		marker, gone, goneErr := e.gmailGoneSince(ctx, c, accountID)
		if goneErr != nil {
			return nil, goneErr
		}
		if unlock, err = e.folderLocks.lock(ctx, "gmail-account:"+accountID); err != nil {
			return nil, err
		}
		if err = e.deleteGmailCopies(accountID, gone); err != nil {
			return nil, err
		}
		changes, backfill = &gmail.HistoryPage{HistoryID: marker}, ""
	}
	if err != nil {
		return nil, err
	}
	ids := []string{}
	added := []string{}
	deleted := []string{}
	for _, h := range changes.History {
		for _, m := range h.Added {
			added = append(added, m.Message.ID)
		}
		for _, m := range h.Messages {
			if !slices.Contains(ids, m.ID) {
				ids = append(ids, m.ID)
			}
		}
		for _, m := range h.Deleted {
			if !slices.Contains(deleted, m.Message.ID) {
				deleted = append(deleted, m.Message.ID)
			}
		}
	}
	if len(ids) > 0 {
		headers, err := c.Metadata(ctx, ids)
		if err != nil {
			return nil, err
		}
		if err = e.cacheGmailChanges(ctx, accountID, headers, added); err != nil {
			return nil, err
		}
		if err = e.reconcileGmailMemberships(accountID, headers); err != nil {
			return nil, err
		}
	}
	if err = e.deleteGmailCopies(accountID, deleted); err != nil {
		return nil, err
	}
	if err = e.repairGmailTrash(ctx, c, accountID); err != nil {
		return nil, err
	}
	if changes.NextPageToken == "" && changes.HistoryID != "" {
		history = changes.HistoryID
	}
	hpage = changes.NextPageToken
	if err = e.folderStore.SetGmailSyncCursor(accountID, history, hpage, backfill); err != nil {
		return nil, err
	}
	unlock()
	unlock = nil
	fs, err := e.folderStore.List(accountID)
	if err != nil {
		return nil, err
	}
	touched := []string{}
	for _, f := range fs {
		changed, err := func() (bool, error) {
			unlock, err := e.folderLocks.lock(ctx, f.ID)
			if err != nil {
				return false, err
			}
			defer unlock()
			current, err := e.folderStore.Get(f.ID)
			if err != nil {
				return false, err
			}
			if current == nil || current.Hidden {
				return false, nil
			}
			label, err := e.folderStore.GmailLabel(accountID, f.ID)
			if err != nil {
				return false, err
			}
			if label != "" {
				counts, err := c.Label(ctx, label)
				if err != nil {
					return false, err
				}
				if err = e.folderStore.UpdateCounts(f.ID, counts.MessagesTotal, counts.MessagesUnread); err != nil {
					return false, err
				}
			}
			return true, e.folderStore.MarkSynced(f.ID)
		}()
		if err != nil {
			return touched, err
		}
		if changed {
			touched = append(touched, f.ID)
		}
	}

	return touched, nil
}

func (e *Engine) deleteGmailCopies(accountID string, ids []string) error {
	for _, id := range ids {
		if err := e.messageStore.DeleteGmailProviderCopies(accountID, id); err != nil {
			return err
		}
	}
	return nil
}

// gmailGoneSince finds the stored messages that are no longer in the mailbox,
// without the change log. Being absent from the listing is not enough: Gmail is
// asked about each such message. The marker is from before the listing, so the
// next sync hears of everything that changes during it.
func (e *Engine) gmailGoneSince(ctx context.Context, c *gmail.Client, accountID string) (marker string, gone []string, err error) {
	if marker, err = c.ProfileHistoryID(ctx); err != nil {
		return "", nil, err
	}
	stored, err := e.messageStore.GmailProviderIDs(accountID)
	if err != nil {
		return "", nil, err
	}
	present := map[string]bool{}
	for req := (gmail.SearchRequest{IncludeSpamTrash: true}); ; {
		page, err := c.Search(ctx, req)
		if err != nil {
			return "", nil, err
		}
		for _, id := range page.MessageIDs {
			present[id] = true
		}
		if req.PageToken = page.NextPageToken; req.PageToken == "" {
			break
		}
	}
	unlisted := slices.DeleteFunc(stored, func(id string) bool { return present[id] })
	found, err := c.Metadata(ctx, unlisted) // leaves out what does not exist
	if err != nil {
		return "", nil, err
	}
	for _, m := range found {
		present[m.ID] = true
	}
	return marker, slices.DeleteFunc(unlisted, func(id string) bool { return present[id] }), nil
}

// cacheGmailChanges stores changed messages and announces those that are new
// here: named in added, and not stored by an earlier sync. A sync that fails
// later runs again, but then finds them stored, so they are announced at once.
func (e *Engine) cacheGmailChanges(ctx context.Context, accountID string, items []gmail.Message, added []string) error {
	known, err := e.messageStore.KnownGmailMessages(accountID, added)
	if err != nil {
		return err
	}
	inbox, err := e.folderStore.GetByType(accountID, folder.TypeInbox)
	if err != nil {
		return err
	}
	var preferred []string
	if inbox != nil {
		preferred = []string{inbox.ID} // a rule for the inbox applies whatever other labels the mail has
	}
	saved, cacheErr := e.CacheGmailResults(ctx, accountID, items, preferred)
	for i, m := range saved {
		if item := items[i]; slices.Contains(added, item.ID) && !known[item.ID] && gmailIncoming(item.LabelIDs) {
			e.announceNew(m, true)
		}
	}
	return cacheErr
}

// gmailArrivals tells which of the messages in a folder's listing came since the
// account's last sync. The others were in the mailbox before, and only had not
// been stored, or not in this folder. The change log tells a message that came
// or changed; an old one with a new label is told by when it was received. A
// day is left for mail that Gmail listed late.
func (e *Engine) gmailArrivals(f *folder.Folder, items []gmail.Message) (map[string]bool, error) {
	cursor, _, _, err := e.folderStore.GmailSyncCursor(f.AccountID)
	if err != nil {
		return nil, err
	}
	synced, err := strconv.ParseUint(cursor, 10, 64)
	if err != nil {
		return nil, nil // no sync yet
	}
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.ID
	}
	known, err := e.messageStore.KnownGmailMessages(f.AccountID, ids)
	if err != nil {
		return nil, err
	}
	since := time.Now()
	if f.LastSync != nil {
		since = *f.LastSync
	}
	since = since.AddDate(0, 0, -1)
	arrived := map[string]bool{}
	for _, item := range items {
		arrived[item.ID] = !known[item.ID] && gmailIncoming(item.LabelIDs) && item.HistoryID > synced && item.Date.After(since)
	}
	return arrived, nil
}

// gmailIncoming tells received mail from sent mail, drafts, spam and trash.
func gmailIncoming(labelIDs []string) bool {
	return slices.Contains(labelIDs, "INBOX") || !slices.ContainsFunc(labelIDs, func(label string) bool {
		return slices.Contains([]string{"SENT", "DRAFT", "SPAM", "TRASH"}, label)
	})
}

// SetGmailClientFactory injects transport policy before starting the engine.
func (e *Engine) SetGmailClientFactory(factory func(gmail.TokenSource) *gmail.Client) {
	e.gmailClientFactory = factory
}

func (e *Engine) LockGmailAccount(ctx context.Context, accountID string) (func(), error) {
	return e.folderLocks.lock(ctx, "gmail-account:"+accountID)
}

// LockGmailAccountForeground takes the account lock for a user action, ahead
// of background sync waiting for it.
func (e *Engine) LockGmailAccountForeground(ctx context.Context, accountID string) (func(), error) {
	return e.folderLocks.lockForeground(ctx, "gmail-account:"+accountID)
}

// gmailPlaces are the labels that put a message in a folder. In the trash or
// spam it keeps its other labels, but Gmail shows it only there.
func gmailPlaces(labelIDs []string) []string {
	bins := []string{}
	for _, bin := range []string{"SPAM", "TRASH"} {
		if slices.Contains(labelIDs, bin) {
			bins = append(bins, bin)
		}
	}
	if len(bins) > 0 {
		return bins
	}
	return labelIDs
}

// gmailMessageIn reports whether a message with these labels belongs in a
// folder. All Mail and Archive have no label of their own.
func gmailMessageIn(f *folder.Folder, label string, labelIDs []string) bool {
	if label != "" {
		return slices.Contains(gmailPlaces(labelIDs), label)
	}
	if slices.Contains(labelIDs, "SPAM") || slices.Contains(labelIDs, "TRASH") {
		return false
	}
	return f.Type == folder.TypeAll || f.Type == folder.TypeArchive && !slices.Contains(labelIDs, "INBOX")
}

// repairGmailTrash asks Gmail about messages filed both in Trash or Spam and
// elsewhere, which Gmail never does, and files them as it says.
func (e *Engine) repairGmailTrash(ctx context.Context, c *gmail.Client, accountID string) error {
	ids, err := e.messageStore.GmailTrashConflicts(accountID, 25)
	if err != nil || len(ids) == 0 {
		return err
	}
	items, err := c.Metadata(ctx, ids)
	if err != nil {
		return err
	}
	gone := slices.DeleteFunc(ids, func(id string) bool {
		return slices.ContainsFunc(items, func(m gmail.Message) bool { return m.ID == id })
	})
	if err = e.deleteGmailCopies(accountID, gone); err != nil {
		return err
	}
	if _, err = e.CacheGmailResults(ctx, accountID, items, nil); err != nil {
		return err
	}
	return e.reconcileGmailMemberships(accountID, items)
}

func (e *Engine) reconcileGmailMemberships(accountID string, items []gmail.Message) error {
	fs, err := e.folderStore.List(accountID)
	if err != nil {
		return err
	}
	labels, err := e.folderStore.GmailLabels(accountID)
	if err != nil {
		return err
	}
	for _, item := range items {
		valid := []string{}
		for _, f := range fs {
			if gmailMessageIn(f, labels[f.ID], item.LabelIDs) {
				valid = append(valid, f.ID)
			}
		}
		if len(valid) > 0 {
			database.YieldToForeground(context.Background(), backgroundYieldLimit)
			if err = e.messageStore.PruneGmailMemberships(accountID, item.ID, valid); err != nil {
				return err
			}
		}
	}
	return nil
}

// backgroundYieldLimit bounds how long one sync write waits for user actions,
// so a long-running foreground request cannot stall sync indefinitely.
const backgroundYieldLimit = 2 * time.Second
