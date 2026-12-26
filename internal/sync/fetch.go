package sync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"io"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/ollisulopuisto/postilaatikko/internal/email/reactions"
	"github.com/ollisulopuisto/postilaatikko/internal/logging"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/smime"
)

// ProcessedBody holds the parsed body content and attachments for a message
type ProcessedBody struct {
	Reaction       *reactions.Info
	MessageID      string
	BodyHTML       string
	BodyText       string
	Snippet        string
	HasAttachments bool
	InboxCategory  string
	Attachments    []*message.Attachment  // Extracted during parsing (no re-parse needed)
	RawBytes       []byte                 // For on-demand attachment content fetch
	SMIMEResult    *smime.SignatureResult // S/MIME verification result
	SMIMERawBody   []byte                 // Raw S/MIME body for on-view processing
	SMIMEEncrypted bool                   // Whether the message is encrypted
	PGPRawBody     []byte                 // Raw PGP body for on-view processing
	PGPEncrypted   bool                   // Whether the message is PGP encrypted

	// Size signals used by shouldChargeFailure to distinguish "true empty
	// body" from "server-side truncation". ReportedSize comes from the
	// IMAP RFC822.SIZE response item; ReceivedBytes is what we actually
	// read from the BODY[] literal. A meaningful shortfall between the
	// two (and below maxMessageSize, to exclude Postilaatikko's own cap) means
	// the FETCH was likely truncated and we should NOT persist the
	// failure — the next sync may succeed.
	ReportedSize  int64
	ReceivedBytes int64
}

// FetchMessageBody fetches the body for a single message on-demand.
// Uses streaming fetch internally to avoid blocking on .Collect().
func (e *Engine) FetchMessageBody(ctx context.Context, accountID, messageID string) (*message.Message, error) {
	if c, err := e.GmailClient(ctx, accountID); err == nil {
		m, err := e.messageStore.Get(messageID)
		if err != nil {
			return nil, err
		}
		if m == nil || m.AccountID != accountID {
			return nil, fmt.Errorf("message account mismatch")
		}
		return e.fetchGmailBody(ctx, c, m)
	} else if !errors.Is(err, gmail.ErrNotCapable) {
		return nil, err
	}

	// Get message from store to get UID and folder
	uid, folderID, err := e.messageStore.GetMessageUIDAndFolder(messageID)
	if err != nil {
		return nil, fmt.Errorf("failed to get message info: %w", err)
	}

	if int32(uid) < 0 {
		return nil, fmt.Errorf("Gmail content requires reconnecting the Google account; local cache identifiers cannot be used with IMAP")
	}

	// Get folder to get path
	f, err := e.folderStore.Get(folderID)
	if err != nil {
		return nil, fmt.Errorf("failed to get folder: %w", err)
	}

	e.log.Debug().
		Str("message_ref", logging.ShortHash(messageID)).
		Uint32("uid", uid).
		Str("folder", f.Path).
		Msg("Fetching message body on-demand")

	// Get a connection from the pool
	conn, err := e.pool.GetConnection(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to get connection: %w", err)
	}
	defer e.pool.Release(conn)

	// Select the mailbox
	_, err = conn.Client().SelectMailbox(ctx, f.Path)
	if err != nil {
		return nil, fmt.Errorf("failed to select mailbox: %w", err)
	}

	// Use fetchMessageBodiesBatch for streaming fetch (avoids .Collect() blocking)
	uidToMessageID := map[uint32]string{uid: messageID}
	results, err := e.fetchMessageBodiesBatch(ctx, conn.Client().RawClient(), uidToMessageID)
	if err != nil {
		return nil, fmt.Errorf("fetch body failed: %w", err)
	}

	result, ok := results[uid]
	if !ok || result == nil {
		// Message no longer exists on server — clean up the ghost
		e.log.Warn().Str("message_ref", logging.ShortHash(messageID)).Uint32("uid", uid).Msg("Message not found on server, deleting ghost")
		if delErr := e.messageStore.Delete(messageID); delErr != nil {
			e.log.Debug().Err(delErr).Str("message_ref", logging.ShortHash(messageID)).Msg("Failed to delete ghost message")
		}
		return nil, fmt.Errorf("message not found on server")
	}

	// Update message in store
	if err := e.messageStore.UpdateBodiesBatch([]message.BodyUpdate{{MessageID: messageID, BodyHTML: result.BodyHTML, BodyText: result.BodyText, Snippet: result.Snippet, HasAttachments: result.HasAttachments, InboxCategory: result.InboxCategory, SMIMERawBody: result.SMIMERawBody, SMIMEEncrypted: result.SMIMEEncrypted, PGPRawBody: result.PGPRawBody, PGPEncrypted: result.PGPEncrypted, Reaction: result.Reaction}}); err != nil {
		return nil, fmt.Errorf("failed to update message body: %w", err)
	}
	if result.InboxCategory != "" {
		if err := e.messageStore.UpdateInboxCategory(messageID, result.InboxCategory); err != nil {
			e.log.Debug().Err(err).Str("message_ref", logging.ShortHash(messageID)).Msg("Failed to update inbox category from body")
		}
	}

	// Store attachments if present
	if result.HasAttachments && e.attachmentStore != nil {
		for _, att := range result.Attachments {
			if err := e.attachmentStore.Create(att); err != nil {
				e.log.Debug().Err(err).Str("filename", att.Filename).Msg("Failed to save attachment metadata")
			}
		}
	}

	// Return updated message
	return e.messageStore.Get(messageID)
}

// fetchMessageBodiesBatch fetches bodies for multiple messages in a single IMAP command
// The mailbox must already be selected by the caller.
// Returns a map of UID -> ProcessedBody for successfully fetched messages.
//
// Uses streaming (Next() loop) instead of Collect() to:
// - Avoid indefinite blocking if connection hangs
// - Allow context cancellation between messages
// - Return partial results if connection dies mid-batch
func (e *Engine) fetchMessageBodiesBatch(ctx context.Context, client *imapclient.Client, uidToMessageID map[uint32]string) (map[uint32]*ProcessedBody, error) {
	if len(uidToMessageID) == 0 {
		return make(map[uint32]*ProcessedBody), nil
	}

	// Check context
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	// Build UID set for batch fetch
	uidSet := imap.UIDSet{}
	for uid := range uidToMessageID {
		uidSet.AddNum(imap.UID(uid))
	}

	e.log.Debug().
		Int("count", len(uidToMessageID)).
		Msg("Fetching message bodies in batch")

	fetchOptions := &imap.FetchOptions{
		UID: true,
		BodySection: []*imap.FetchItemBodySection{
			{
				Specifier: imap.PartSpecifierNone, // Full message
				Peek:      true,                   // Don't mark as read
			},
		},
		RFC822Size: true,
	}

	fetchCmd := client.Fetch(uidSet, fetchOptions)
	results := make(map[uint32]*ProcessedBody)

	// Stream messages one at a time instead of blocking on Collect()
	// This allows cancellation between messages and returns partial results on error
	for {
		// Check for cancellation between messages
		if ctx.Err() != nil {
			fetchCmd.Close()
			e.log.Warn().
				Int("fetched", len(results)).
				Int("requested", len(uidToMessageID)).
				Msg("Fetch cancelled, returning partial results")
			return results, ctx.Err()
		}

		msg := fetchCmd.Next()
		if msg == nil {
			break
		}

		// Extract UID and body section from streamed message
		var fetchedUID imap.UID
		var rawBytes []byte
		var gotBodySection bool
		var reportedSize int64 // RFC822.SIZE; 0 if server didn't return it

		for {
			item := msg.Next()
			if item == nil {
				break
			}

			switch data := item.(type) {
			case imapclient.FetchItemDataUID:
				fetchedUID = data.UID
			case imapclient.FetchItemDataRFC822Size:
				// Captured so shouldChargeFailure can compare against bytes
				// actually read and detect server-side truncation before
				// persisting body_failed = 1.
				reportedSize = int64(data.Size)
			case imapclient.FetchItemDataBodySection:
				gotBodySection = true
				// Read body from literal reader with size limit to prevent memory exhaustion
				if data.Literal != nil {
					lr := io.LimitReader(data.Literal, maxMessageSize)
					var err error
					rawBytes, err = io.ReadAll(lr)
					if err != nil {
						e.log.Warn().
							Err(err).
							Uint32("uid", uint32(fetchedUID)).
							Msg("Failed to read body literal, continuing with partial data")
						// Keep whatever we got (may be partial)
					}
					// Log if we hit the size limit
					if int64(len(rawBytes)) == maxMessageSize {
						e.log.Warn().
							Uint32("uid", uint32(fetchedUID)).
							Int64("maxSize", maxMessageSize).
							Msg("Message body truncated at size limit")
					}
				} else {
					e.log.Warn().
						Uint32("uid", uint32(fetchedUID)).
						Msg("Body section has nil Literal reader")
				}
			}
		}

		// Log if we didn't receive a body section at all
		if !gotBodySection && fetchedUID != 0 {
			e.log.Warn().
				Uint32("uid", uint32(fetchedUID)).
				Msg("No body section in IMAP response for message")
		}

		uid := uint32(fetchedUID)
		if uid == 0 {
			e.log.Warn().Msg("Received message without UID in batch response")
			continue
		}

		messageID, ok := uidToMessageID[uid]
		if !ok {
			e.log.Warn().Uint32("uid", uid).Msg("Received unexpected UID in batch response")
			continue
		}

		if len(rawBytes) == 0 {
			e.log.Warn().Uint32("uid", uid).Str("message_ref", logging.ShortHash(messageID)).Msg("Empty message body — deleting ghost message")
			if delErr := e.messageStore.Delete(messageID); delErr != nil {
				e.log.Warn().Err(delErr).Str("message_ref", logging.ShortHash(messageID)).Msg("Failed to delete ghost message")
			}
			continue
		}

		e.log.Debug().
			Uint32("uid", uid).
			Int("bodySize", len(rawBytes)).
			Msg("Processing message body")

		// Parse body content with timeout, extracting attachments in the same pass
		parsed := e.readBody(rawBytes, messageID, 30*time.Second)
		bodyHTML := parsed.BodyHTML

		// Generate snippet
		var snippet string
		if parsed.BodyText != "" {
			snippet = generateSnippet(parsed.BodyText, 200)
		} else if bodyHTML != "" {
			snippet = generateSnippet(stripHTMLTags(bodyHTML), 200)
		}

		results[uid] = &ProcessedBody{
			Reaction:       parsed.Reaction,
			MessageID:      messageID,
			BodyHTML:       bodyHTML,
			BodyText:       parsed.BodyText,
			Snippet:        snippet,
			HasAttachments: parsed.HasAttachments,
			InboxCategory:  classifyBodyCategory(parsed.BodyText, bodyHTML),
			Attachments:    parsed.Attachments,
			RawBytes:       rawBytes,
			SMIMEResult:    parsed.SMIMEResult,
			SMIMERawBody:   parsed.SMIMERawBody,
			SMIMEEncrypted: parsed.SMIMEEncrypted,
			PGPRawBody:     parsed.PGPRawBody,
			PGPEncrypted:   parsed.PGPEncrypted,
			ReportedSize:   reportedSize,
			ReceivedBytes:  int64(len(rawBytes)),
		}
	}

	if err := fetchCmd.Close(); err != nil {
		e.log.Warn().Err(err).
			Int("fetched", len(results)).
			Int("requested", len(uidToMessageID)).
			Msg("Fetch close error, returning partial results")
		// Return what we have, don't fail completely
		// Partial content is better than no content
	}

	e.log.Debug().
		Int("fetched", len(results)).
		Int("requested", len(uidToMessageID)).
		Msg("Batch fetch complete")

	return results, nil
}

// bodyTruncationThreshold is the fraction of the IMAP-reported size below
// which a received body is considered suspiciously short — likely truncated
// in transit rather than legitimately empty. Tuned for the typical case of
// a multipart message: small IMAP framing variations stay above this floor,
// but a real loss of bytes (a clearly-cut-off response) falls under it.
const bodyTruncationThreshold = 0.8

// shouldChargeFailure decides whether a message that came back with no
// usable body should be persisted as body_failed=1. Returns false when the
// signals suggest the failure was a transient truncation, in which case
// the next sync may succeed — so we want to retry rather than permanently
// skip the message.
//
// Decision table (all comparisons in bytes):
//
//	reportedSize == 0          → charge   (no signal to defer on; treat as definitive)
//	received    >= maxMsgSize  → charge   (Postilaatikko's own cap, not server truncation; next fetch hits same wall)
//	received    <  reported*T  → DON'T    (clear shortfall; likely server-side truncation)
//	otherwise                  → charge   (received is close enough to expected; the empty body is real)
//
// Kept as a pure function (no Engine receiver) so it can be unit-tested
// against synthetic inputs without standing up a full sync engine.
func shouldChargeFailure(receivedBytes, reportedSize int64) bool {
	if reportedSize <= 0 {
		return true
	}
	if receivedBytes >= maxMessageSize {
		return true
	}
	threshold := int64(float64(reportedSize) * bodyTruncationThreshold)
	return receivedBytes >= threshold
}

// FetchRawMessage fetches the raw RFC822 content of a message from the IMAP server.
// Uses streaming fetch to avoid blocking on .Collect().
func (e *Engine) FetchRawMessage(ctx context.Context, accountID, folderID string, uid uint32) ([]byte, error) {
	return e.fetchRawMessage(ctx, accountID, folderID, uid, false)
}

// FetchRawMessageForRepair requires current IMAP UID, exact RFC822.SIZE and a
// successful command completion. Partial results may render but may not repair.
func (e *Engine) FetchRawMessageForRepair(ctx context.Context, accountID, folderID string, uid uint32) ([]byte, error) {
	return e.fetchRawMessage(ctx, accountID, folderID, uid, true)
}

func (e *Engine) fetchRawMessage(ctx context.Context, accountID, folderID string, uid uint32, strict bool) ([]byte, error) {
	if c, err := e.GmailClient(ctx, accountID); err == nil {
		if strict {
			return nil, fmt.Errorf("Gmail-native repair unsupported")
		}
		m, err := e.messageStore.GmailMessageByCacheKey(accountID, folderID, uid)
		if err == nil && m == nil {
			m, err = e.messageStore.GetByUID(folderID, uid)
		}
		if err != nil {
			return nil, err
		}
		if m == nil || m.AccountID != accountID {
			return nil, fmt.Errorf("message account mismatch")
		}
		id, err := e.GmailProviderID(ctx, c, m)
		if err != nil {
			return nil, err
		}
		return c.Raw(ctx, id)
	} else if !errors.Is(err, gmail.ErrNotCapable) {
		return nil, err
	}
	if int32(uid) < 0 {
		return nil, fmt.Errorf("local cache key cannot be used as an IMAP UID")
	}

	// Get folder path
	f, err := e.folderStore.Get(folderID)
	if err != nil {
		return nil, fmt.Errorf("failed to get folder: %w", err)
	}
	if f == nil {
		return nil, fmt.Errorf("folder not found: %s", folderID)
	}
	if f.AccountID != accountID {
		return nil, fmt.Errorf("raw message folder account mismatch")
	}

	// Get a connection from the pool
	conn, err := e.pool.GetConnection(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to get connection: %w", err)
	}
	defer e.pool.Release(conn)

	// Select the mailbox
	selected, err := conn.Client().SelectMailbox(ctx, f.Path)
	if err != nil {
		return nil, fmt.Errorf("failed to select mailbox: %w", err)
	}

	if strict && (selected == nil || f.UIDValidity == 0 || selected.UIDValidity != f.UIDValidity) {
		return nil, fmt.Errorf("repair requires matching known UIDVALIDITY")
	}

	// Fetch the raw message
	uidSet := imap.UIDSet{}
	uidSet.AddNum(imap.UID(uid))

	fetchOptions := &imap.FetchOptions{
		UID: true, RFC822Size: true,
		BodySection: []*imap.FetchItemBodySection{
			{
				Specifier: imap.PartSpecifierNone,
				Peek:      true,
			},
		},
	}

	fetchCmd := conn.Client().RawClient().Fetch(uidSet, fetchOptions)

	// Stream the single message instead of blocking on Collect()
	var rawBytes []byte
	var fetchedUID uint32
	var reportedSize int64

	msg := fetchCmd.Next()
	if msg == nil {
		fetchCmd.Close()
		return nil, fmt.Errorf("message not found: UID %d", uid)
	}

	// Extract body section from streamed message
	for {
		item := msg.Next()
		if item == nil {
			break
		}

		switch data := item.(type) {
		case imapclient.FetchItemDataUID:
			fetchedUID = uint32(data.UID)
		case imapclient.FetchItemDataRFC822Size:
			reportedSize = data.Size
		}
		if data, ok := item.(imapclient.FetchItemDataBodySection); ok {
			if data.Literal != nil {
				lr := io.LimitReader(data.Literal, maxMessageSize+1)
				rawBytes, err = io.ReadAll(lr)
				if err != nil {
					fetchCmd.Close()
					return nil, fmt.Errorf("failed to read message body: %w", err)
				}
			}
		}
	}

	closeErr := fetchCmd.Close()
	if strict {
		if err := validateRepairFetch(uid, fetchedUID, reportedSize, len(rawBytes), closeErr); err != nil {
			return nil, err
		}
	}

	if len(rawBytes) == 0 {
		return nil, fmt.Errorf("message body not found: UID %d", uid)
	}

	return rawBytes, nil
}

// buildMessageFromStreamedData constructs a Message from streamed IMAP data.
// Used by FetchServerMessage for server search results.
func (e *Engine) buildMessageFromStreamedData(accountID, folderID string, uid imap.UID, envelope *imap.Envelope, flags []imap.Flag, rfc822Size int64, rawBytes []byte) *message.Message {
	m := &message.Message{
		AccountID:  accountID,
		FolderID:   folderID,
		UID:        uint32(uid),
		ReceivedAt: time.Now().UTC(),
		Size:       int(rfc822Size),
	}

	// Parse envelope using shared helper
	applyEnvelopeToMessage(m, envelope)

	// Extract References and Disposition-Notification-To from raw message
	var references []string
	if len(rawBytes) > 0 {
		references = e.extractReferences(rawBytes)
		m.ReadReceiptTo = e.extractDispositionNotificationTo(rawBytes)
	}

	// Store references as JSON array
	if len(references) > 0 {
		refsJSON, _ := json.Marshal(references)
		m.References = string(refsJSON)
	}

	// Parse flags using shared helper
	applyFlagsToMessage(m, flags)

	// Parse message body
	if len(rawBytes) > 0 {
		bodyText, bodyHTML, hasAttachments := e.parseMessageBody(rawBytes)
		m.BodyText = bodyText
		m.HasAttachments = hasAttachments

		// Sanitize HTML
		if bodyHTML != "" {
			m.BodyHTML = e.sanitizer.Sanitize(bodyHTML)
		}

		// Generate snippet
		if bodyText != "" {
			m.Snippet = generateSnippet(bodyText, 200)
		} else if bodyHTML != "" {
			m.Snippet = generateSnippet(stripHTMLTags(bodyHTML), 200)
		}
	}

	return m
}

// FetchRawAttachment requires an IMAP generation and a complete exact fetch.
// Gmail cache keys resolve by provider identity and never enter the IMAP path.
func (e *Engine) FetchRawAttachment(ctx context.Context, accountID, folderID string, uid uint32) ([]byte, error) {
	_, err := e.GmailClient(ctx, accountID)
	if err == nil {
		return e.FetchRawMessage(ctx, accountID, folderID, uid)
	}
	if !errors.Is(err, gmail.ErrNotCapable) {
		return nil, err
	}
	return e.fetchRawMessage(ctx, accountID, folderID, uid, true)
}
