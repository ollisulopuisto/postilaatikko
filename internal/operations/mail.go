// Package operations defines explicit, account-qualified targets for mail
// mutations. UI surfaces should resolve these targets before calling the
// existing mutation methods, which retain their undo, sync and event behavior.
package operations

import (
	"errors"
	"fmt"
	"strings"

	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

type TargetKind string

const (
	TargetMessage         TargetKind = "message"
	TargetMatchedMessages TargetKind = "matched_messages"
	TargetThread          TargetKind = "thread"
	// TargetFolder stands for the read or the unread messages of a folder. It
	// can only be looked up (ResolveFolder): an action needs the messages named,
	// so that it changes what was there when the user asked.
	TargetFolder TargetKind = "folder"
	// TargetMessageIDs names messages without their accounts. It too can only be
	// looked up: the answer has the account of each.
	TargetMessageIDs TargetKind = "message_ids"
)

// MessageRef identifies one local copy of a message. AccountID is required:
// duplicate copies of the same email in two accounts are different targets.
type MessageRef struct {
	AccountID string `json:"accountId"`
	MessageID string `json:"messageId"`
}

// ThreadRef identifies a whole thread within one account.
type ThreadRef struct {
	AccountID string `json:"accountId"`
	ThreadID  string `json:"threadId"`
}

// FolderRef identifies the read or the unread messages of one account's folder.
type FolderRef struct {
	AccountID string `json:"accountId"`
	FolderID  string `json:"folderId"`
	IsRead    bool   `json:"isRead"`
}

// Target describes exactly what a surface intended to act on. A matched set
// is the displayed subset of a thread (for example, a virtual-folder result);
// a thread target explicitly opts into every locally known message in it.
type Target struct {
	Kind     TargetKind   `json:"kind"`
	Messages []MessageRef `json:"messages,omitempty"`
	Thread   *ThreadRef   `json:"thread,omitempty"`
	Folder   *FolderRef   `json:"folder,omitempty"`
	// MessageIDs is only for TargetMessageIDs.
	MessageIDs []string `json:"messageIds,omitempty"`
}

type MessageLookup interface {
	GetByIDs(ids []string) ([]*message.Message, error)
	GetMessageIDsInThread(accountID, threadID string) ([]string, error)
}

// FolderLookup lists the read or the unread messages of an account's folder.
type FolderLookup interface {
	MessageIDsInFolder(ref FolderRef) ([]string, error)
}

// ResolveFolder names the messages of a folder target. There may be none.
func ResolveFolder(target Target, lookup FolderLookup) ([]MessageRef, error) {
	if target.Kind != TargetFolder || len(target.Messages) != 0 || target.Thread != nil {
		return nil, errors.New("folder target cannot include other references")
	}
	if target.Folder == nil || strings.TrimSpace(target.Folder.AccountID) == "" || strings.TrimSpace(target.Folder.FolderID) == "" {
		return nil, errors.New("folder target needs accountId and folderId")
	}
	ids, err := lookup.MessageIDsInFolder(*target.Folder)
	if err != nil {
		return nil, fmt.Errorf("resolve folder target: %w", err)
	}
	refs := make([]MessageRef, len(ids))
	for i, id := range ids {
		refs[i] = MessageRef{AccountID: target.Folder.AccountID, MessageID: id}
	}
	return refs, nil
}

// Resolve validates the requested target against the local message store and
// returns only message IDs. Thread IDs are resolved by the store's thread
// query; they are never forwarded to a message-ID mutation API.
func Resolve(target Target, lookup MessageLookup) ([]string, error) {
	if lookup == nil {
		return nil, errors.New("message lookup is unavailable")
	}
	switch target.Kind {
	case TargetMessage, TargetMatchedMessages:
		if target.Thread != nil {
			return nil, errors.New("message target cannot include a thread reference")
		}
		if len(target.Messages) == 0 {
			return nil, errors.New("message target must include at least one message")
		}
		if target.Kind == TargetMessage && len(target.Messages) != 1 {
			return nil, errors.New("single-message target must include exactly one message")
		}
		ids := make([]string, 0, len(target.Messages))
		seen := make(map[string]struct{}, len(target.Messages))
		for _, ref := range target.Messages {
			if strings.TrimSpace(ref.AccountID) == "" || strings.TrimSpace(ref.MessageID) == "" {
				return nil, errors.New("message reference needs accountId and messageId")
			}
			if _, ok := seen[ref.MessageID]; ok {
				return nil, fmt.Errorf("duplicate message reference %q", ref.MessageID)
			}
			seen[ref.MessageID] = struct{}{}
			ids = append(ids, ref.MessageID)
		}
		messages, err := lookup.GetByIDs(ids)
		if err != nil {
			return nil, fmt.Errorf("validate message target: %w", err)
		}
		if len(messages) != len(target.Messages) {
			return nil, errors.New("one or more target messages no longer exist")
		}
		actualAccounts := make(map[string]string, len(messages))
		for _, item := range messages {
			actualAccounts[item.ID] = item.AccountID
		}
		for _, ref := range target.Messages {
			if actualAccounts[ref.MessageID] != ref.AccountID {
				return nil, fmt.Errorf("message %q does not belong to account %q", ref.MessageID, ref.AccountID)
			}
		}
		return ids, nil
	case TargetThread:
		if len(target.Messages) != 0 {
			return nil, errors.New("thread target cannot include message references")
		}
		if target.Thread == nil || strings.TrimSpace(target.Thread.AccountID) == "" || strings.TrimSpace(target.Thread.ThreadID) == "" {
			return nil, errors.New("thread target needs accountId and threadId")
		}
		ids, err := lookup.GetMessageIDsInThread(target.Thread.AccountID, target.Thread.ThreadID)
		if err != nil {
			return nil, fmt.Errorf("resolve thread target: %w", err)
		}
		if len(ids) == 0 {
			return nil, errors.New("target thread no longer exists")
		}
		return ids, nil
	default:
		return nil, fmt.Errorf("unknown mail target kind %q", target.Kind)
	}
}
