package mailservice

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

const personFilesPage = 25

// PersonThreads lists the conversations with an address from the local index.
func (s *Service) PersonThreads(ctx context.Context, email string, offset, limit int) (*message.PersonThreads, error) {
	return s.messageStore.ListPersonThreads(ctx, email, offset, limit)
}

// PersonAttachments lists attachments of the mail with an address. Without
// provider it answers at once from downloaded mail. With provider it also asks
// Gmail for the names of the rest, a page at a time; no file is downloaded.
func (s *Service) PersonAttachments(ctx context.Context, email, cursor string, provider bool) (*message.PersonAttachments, error) {
	page, err := s.messageStore.ListPersonAttachments(ctx, email)
	if err != nil {
		return nil, err
	}
	query, askable := personFilesQuery(email)
	if !provider || !askable || s.syncEngine == nil {
		return page, nil
	}
	tokens := map[string]string{}
	if cursor != "" {
		data, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil || json.Unmarshal(data, &tokens) != nil {
			return nil, errors.New("invalid cursor")
		}
	}
	accounts, err := s.accountStore.List()
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, item := range page.Items {
		known[item.MessageID] = true
	}
	if cursor != "" { // the first page had the downloaded mail
		page.Items, page.Pending = []*message.PersonAttachment{}, 0
	}
	next := map[string]string{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, acc := range accounts {
		token, more := tokens[acc.ID]
		if !acc.Enabled || (cursor != "" && !more) {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			items, nextToken, err := s.personFiles(gmail.WithForeground(ctx), acc, email, query, token)
			mu.Lock()
			defer mu.Unlock()
			if errors.Is(err, gmail.ErrNotCapable) {
				return // not a Gmail account: only downloaded mail is known
			}
			if err != nil {
				page.Issues = append(page.Issues, message.PersonIssue{AccountName: acc.Name, Message: err.Error(),
					Reauthorize: errors.Is(err, gmail.ErrReauthRequired) || errors.Is(err, gmail.ErrInsufficientScope)})
				return
			}
			if cursor == "" {
				page.Pending -= page.PendingByAccount[acc.ID]
			}
			for _, item := range items {
				if !known[item.MessageID] {
					page.Items = append(page.Items, item)
				}
			}
			if nextToken != "" {
				next[acc.ID] = nextToken
			}
		}()
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	slices.SortStableFunc(page.Items, func(a, b *message.PersonAttachment) int { return b.Date.Compare(a.Date) })
	if len(next) > 0 {
		data, err := json.Marshal(next)
		if err != nil {
			return nil, err
		}
		page.Cursor = base64.RawURLEncoding.EncodeToString(data)
	}
	return page, nil
}

// personFilesQuery is the Gmail search for mail with attachments between the
// user and email. An address that could change the query is not asked for.
func personFilesQuery(email string) (string, bool) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || strings.ContainsAny(email, " \t\r\n\"(){}<>,;:\\") {
		return "", false
	}
	return "has:attachment -in:spam -in:trash -in:drafts {from:" + email + " (from:me {to:" + email + " cc:" + email + "})}", true
}

func (s *Service) personFiles(ctx context.Context, acc *account.Account, email, query, token string) ([]*message.PersonAttachment, string, error) {
	client, err := s.syncEngine.GmailClient(ctx, acc.ID)
	if err != nil {
		return nil, "", err
	}
	found, err := client.Search(ctx, gmail.SearchRequest{Query: query, PageToken: token, Limit: personFilesPage})
	if err != nil || len(found.MessageIDs) == 0 {
		if err != nil {
			return nil, "", err
		}
		return nil, found.NextPageToken, nil
	}
	local, err := s.messageStore.GmailLocalIDs(ctx, acc.ID, found.MessageIDs)
	if err != nil {
		return nil, "", err
	}
	// Mail that has not been synced yet gets its headers first, so that every
	// attachment leads to a message that can be opened.
	if missing := slices.DeleteFunc(slices.Clone(found.MessageIDs), func(id string) bool { return local[id] != "" }); len(missing) > 0 {
		if err := s.cachePersonMail(ctx, client, acc.ID, missing); err != nil {
			return nil, "", err
		}
		if local, err = s.messageStore.GmailLocalIDs(ctx, acc.ID, found.MessageIDs); err != nil {
			return nil, "", err
		}
	}
	messages, err := client.Files(ctx, found.MessageIDs)
	if err != nil {
		return nil, "", err
	}
	var items []*message.PersonAttachment
	for _, provider := range messages {
		if local[provider.ID] == "" {
			continue
		}
		m, err := s.messageStore.Get(local[provider.ID])
		if err != nil {
			return nil, "", err
		}
		if m == nil || !message.IsMailWith(m, email) {
			continue
		}
		thread := m.ThreadID
		if thread == "" {
			thread = m.ID
		}
		for _, file := range provider.Files {
			items = append(items, &message.PersonAttachment{AccountID: acc.ID, FolderID: m.FolderID, ThreadID: thread, MessageID: m.ID,
				Filename: file.Name, ContentType: file.ContentType, Size: file.Size, Subject: m.Subject, Date: m.Date})
		}
	}
	return items, found.NextPageToken, nil
}

func (s *Service) cachePersonMail(ctx context.Context, client *gmail.Client, accountID string, ids []string) error {
	headers, err := client.Metadata(ctx, ids)
	if err != nil {
		return err
	}
	unlock, err := s.syncEngine.LockGmailAccountForeground(ctx, accountID)
	if err != nil {
		return err
	}
	defer unlock()
	_, err = s.syncEngine.CacheGmailResults(ctx, accountID, headers, nil)
	return err
}
