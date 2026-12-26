// Package sync provides IMAP synchronization functionality
package sync

import (
	"context"
	"io"
	gosync "sync"
	"time"

	gomessage "github.com/emersion/go-message"
	"github.com/ollisulopuisto/postilaatikko/internal/account"
	"github.com/ollisulopuisto/postilaatikko/internal/email"
	"github.com/ollisulopuisto/postilaatikko/internal/email/reactions"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	imapPkg "github.com/ollisulopuisto/postilaatikko/internal/imap"
	"github.com/ollisulopuisto/postilaatikko/internal/logging"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/pgp"
	"github.com/ollisulopuisto/postilaatikko/internal/smime"
	"github.com/rs/zerolog"
)

func init() {
	// Don't let go-message decode charset - return raw bytes and we'll decode ourselves
	// This gives us full control over charset detection and handling of mislabeled encodings
	gomessage.CharsetReader = func(charsetName string, r io.Reader) (io.Reader, error) {
		// Just return the original reader - we'll handle charset conversion in decodeCharset()
		return r, nil
	}
}

// Batch sizes for incremental sync
const (
	headerBatchSize = 50 // Messages per batch for header fetch
)

// Body fetch batch limits (hybrid byte + count based, like Geary)
const (
	bodyBatchMaxBytes    = 512 * 1024 // 512KB max per batch (memory safety)
	bodyBatchMaxMessages = 50         // Never more than 50 messages per batch
	bodyBatchMinMessages = 1          // At least 1 message per batch (for oversized emails)
	bodyBatchQueryLimit  = 200        // Query more candidates to allow byte-based batching
)

// Size limits for reading to prevent memory exhaustion
const (
	maxPartSize          = 10 * 1024 * 1024 // 10MB max for a single MIME part
	maxMessageSize       = 50 * 1024 * 1024 // 50MB max for entire raw message
	maxInlineContentSize = 5 * 1024 * 1024  // 5MB max for inline image content (stored in DB)
)

// ParsedBody holds the result of parsing a message body, including attachments
type ParsedBody struct {
	Reaction       *reactions.Info
	ReactionTarget string
	BodyText       string
	BodyHTML       string
	HasAttachments bool
	Attachments    []*message.Attachment  // Extracted attachment metadata (content only for inline)
	SMIMEResult    *smime.SignatureResult // S/MIME verification result (nil if not S/MIME)
	SMIMERawBody   []byte                 // Raw S/MIME body for on-view processing
	SMIMEEncrypted bool                   // Whether the message is encrypted
	PGPRawBody     []byte                 // Raw PGP body for on-view processing
	PGPEncrypted   bool                   // Whether the message is PGP encrypted
	UnsafeContent  bool                   // True if message has non-compliant encoding
}

// Retry limits for error recovery
const (
	maxMessageRetries    = 3 // Max retries per message before giving up
	maxConnectionRetries = 3 // Max connection recovery attempts before aborting
)

// SyncProgress holds progress information for sync operations
type SyncProgress struct {
	AccountID string `json:"accountId"`
	FolderID  string `json:"folderId"`
	Fetched   int    `json:"fetched"`
	Total     int    `json:"total"`
	Phase     string `json:"phase"` // "headers" or "bodies"
}

// ProgressCallback is called with sync progress updates
type ProgressCallback func(progress SyncProgress)

// NewMessageHandler is invoked for each message persisted as new by the
// header sync (messages whose UID was not already local). Implementations
// must be safe for concurrent use and must not block: the engine calls the
// handler from a goroutine so routing side effects never delay the header
// fetch.
type NewMessageHandler func(accountID, folderID string, msg *message.Message)

// Engine handles synchronization between IMAP server and local storage
type Engine struct {
	folderCatalogChanged func(string)
	pool                 *imapPkg.Pool
	accountStore         *account.Store
	folderStore          *folder.Store
	messageStore         *message.Store
	attachmentStore      *message.AttachmentStore
	attachExtractor      *email.AttachmentExtractor
	sanitizer            *email.Sanitizer
	log                  zerolog.Logger
	progressCallback     ProgressCallback
	newMessageHandler    NewMessageHandler
	smimeVerifier        *smime.Verifier
	pgpVerifier          *pgp.Verifier
	bodyReader           BodyReader // nil reads mail in this process

	// Per-folder counter driving the periodic full flag sweep for large
	// mailboxes on the CONDSTORE fast-path (see runFlagSync / condstore.go).
	flagSweepMu      gosync.Mutex
	flagSweepCounter map[string]int

	// Per-folder serialization of sync runs (see folderlock.go). Header/flag
	// reconciles and body fetches lock under separate key namespaces so a
	// header sync never queues behind a long body download.
	folderLocks folderLocks

	// Gmail API search (see gmail_search.go). gmailTokens is nil until the app
	// wires it; gmailBlocked remembers accounts whose Gmail API calls recently
	// failed with a capability error so searches go straight to IMAP.
	gmailTokens        GmailTokenSource
	gmailClientFactory func(gmail.TokenSource) *gmail.Client
	gmailBaseURL       string // test hook; empty means the real API
	gmailBlockMu       gosync.Mutex
	gmailBlocked       map[string]time.Time
	gmailStates        map[string]GmailAPIStatus
	gmailBudgets       map[string]*gmail.Budget // protected by gmailBlockMu
}

// NewEngine creates a new sync engine
func NewEngine(pool *imapPkg.Pool, accountStore *account.Store, folderStore *folder.Store, messageStore *message.Store, attachmentStore *message.AttachmentStore) *Engine {
	return &Engine{
		pool:             pool,
		accountStore:     accountStore,
		folderStore:      folderStore,
		messageStore:     messageStore,
		attachmentStore:  attachmentStore,
		attachExtractor:  email.NewAttachmentExtractor(),
		sanitizer:        email.NewSanitizer(),
		log:              logging.WithComponent("sync"),
		flagSweepCounter: map[string]int{},
		folderLocks:      folderLocks{locks: map[string]chan struct{}{}},
		gmailBlocked:     map[string]time.Time{},
		gmailStates:      map[string]GmailAPIStatus{},
	}
}

// GetPoolConnection acquires a connection from the IMAP connection pool.
// Caller must release with ReleasePoolConnection when done.
func (e *Engine) GetPoolConnection(ctx context.Context, accountID string) (*imapPkg.PooledConnection, error) {
	return e.pool.GetConnection(ctx, accountID)
}

// ReleasePoolConnection returns a connection to the pool.
func (e *Engine) ReleasePoolConnection(conn *imapPkg.PooledConnection) {
	e.pool.Release(conn)
}

// SetProgressCallback sets the callback function for progress updates
func (e *Engine) SetProgressCallback(callback ProgressCallback) {
	e.progressCallback = callback
}

// SetNewMessageHandler registers the callback invoked for each newly
// persisted message during header sync. Passing nil disables the callback.
func (e *Engine) SetNewMessageHandler(handler NewMessageHandler) {
	e.newMessageHandler = handler
}

// announceNew gives a message just stored for the first time to the handler,
// without waiting: a filter move must not hold up the rest of the sync.
func (e *Engine) announceNew(msg *message.Message) {
	handler := e.newMessageHandler
	if handler == nil {
		return
	}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				e.log.Error().Interface("panic", r).
					Str("account_id", msg.AccountID).
					Str("folder_id", msg.FolderID).
					Msg("New-message handler panicked")
			}
		}()
		handler(msg.AccountID, msg.FolderID, msg)
	}()
}

// SetSMIMEVerifier sets the S/MIME verifier for signature verification during body parsing
func (e *Engine) SetSMIMEVerifier(verifier *smime.Verifier) {
	e.smimeVerifier = verifier
}

// SetPGPVerifier sets the PGP verifier for signature verification during body parsing
func (e *Engine) SetPGPVerifier(verifier *pgp.Verifier) {
	e.pgpVerifier = verifier
}

// ParseRawBody parses raw message bytes into body text/HTML.
// This is a convenience wrapper around ParseDecryptedBody for callers that only need text.
func (e *Engine) ParseRawBody(raw []byte) (bodyHTML, bodyText string) {
	parsed := e.ParseDecryptedBody(raw, "")
	return parsed.BodyHTML, parsed.BodyText
}

// ParseDecryptedBody parses raw message bytes (e.g. from a decrypted S/MIME or PGP envelope)
// and returns the full ParsedBody including attachments.
// This is used by the app layer for on-view processing of encrypted messages.
func (e *Engine) ParseDecryptedBody(raw []byte, messageID string) *ParsedBody {
	parsed := e.parseMessageBodyInternal(raw, messageID)

	parsed.BodyHTML = e.cleanHere(parsed.BodyHTML)

	return parsed
}

// emitProgress sends progress updates if a callback is set
func (e *Engine) emitProgress(accountID, folderID string, fetched, total int, phase string) {
	if e.progressCallback != nil {
		e.progressCallback(SyncProgress{
			AccountID: accountID,
			FolderID:  folderID,
			Fetched:   fetched,
			Total:     total,
			Phase:     phase,
		})
	}
}

// SetFolderCatalogChangedHandler installs a pre-start nonblocking catalog invalidation hook.
func (e *Engine) SetFolderCatalogChangedHandler(handler func(string)) {
	e.folderCatalogChanged = handler
}
