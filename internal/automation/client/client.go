package client

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/contact"
	coreapi "github.com/ollisulopuisto/postilaatikko/internal/core/api/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"github.com/ollisulopuisto/postilaatikko/internal/mailfilter"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/operations"
	"github.com/ollisulopuisto/postilaatikko/internal/perflog"
	"github.com/ollisulopuisto/postilaatikko/internal/replylater"
	"github.com/ollisulopuisto/postilaatikko/internal/replyreminder"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"
	"github.com/ollisulopuisto/postilaatikko/internal/sync"
	"github.com/ollisulopuisto/postilaatikko/internal/triage"
	"github.com/ollisulopuisto/postilaatikko/internal/views"
	"github.com/ollisulopuisto/postilaatikko/internal/virtualfolder"
)

// Client interacts with Postilaatikko's local automation API.
type Client struct {
	endpoint   string
	token      string
	httpClient *http.Client
	cleanHTML  func(string) string
}

// Config configures a Client instance.
type Config struct {
	Endpoint string
	Token    string
	Timeout  time.Duration
	// Transport optionally overrides the HTTP round tripper, for example to
	// inject latency or count requests in benchmarks. Nil uses the default.
	Transport http.RoundTripper
	// CleanHTML, when set, runs on all HTML in the helper's answers: messages,
	// reply blocks, prepared replies, drafts and signatures. The helper cleans
	// mail too, but a program that shows it must not depend on that.
	CleanHTML func(string) string
}

// New creates an automation Client.
func New(cfg Config) *Client {
	endpoint := strings.TrimRight(cfg.Endpoint, "/")
	if endpoint == "" {
		endpoint = "http://127.0.0.1:8029"
	}
	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}

	return &Client{
		endpoint:  endpoint,
		token:     cfg.Token,
		cleanHTML: cfg.CleanHTML,
		httpClient: &http.Client{
			Timeout:   timeout,
			Transport: perflog.Transport{Base: cfg.Transport},
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				req.Header.Del(perflog.Header)
				if len(via) >= 10 {
					return fmt.Errorf("too many redirects")
				}
				return nil
			},
		},
	}
}

func (c *Client) doRequest(ctx context.Context, method, path string, body any, idempotencyKey string) ([]byte, error) {
	return c.doRequestWithHeaders(ctx, method, path, body, idempotencyKey, nil)
}

func (c *Client) doRequestWithHeaders(ctx context.Context, method, path string, body any, idempotencyKey string, headers map[string]string) ([]byte, error) {
	var bodyReader io.Reader
	var requestBytes []byte
	defer func() { clear(requestBytes) }()
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("marshal request: %w", err)
		}
		requestBytes = data
		bodyReader = bytes.NewReader(requestBytes)
	}

	url := c.endpoint + path
	req, err := http.NewRequestWithContext(ctx, method, url, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.token)
	if bodyReader != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if timedOut(ctx, err) {
			return nil, &TimeoutError{Path: path, Budget: c.httpClient.Timeout, Err: err}
		}
		return nil, fmt.Errorf("execute request: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		if timedOut(ctx, err) {
			return nil, &TimeoutError{Path: path, Budget: c.httpClient.Timeout, Err: err}
		}
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errResp v1.ErrorResponse
		if jsonErr := json.Unmarshal(respBytes, &errResp); jsonErr == nil && errResp.Error.Code != "" {
			return nil, &APIError{StatusCode: resp.StatusCode, Fault: v1.NewFault(errResp.Error.Code, errResp.Error.Message, errResp.Error.Retryable, nil)}
		}
		return nil, &HTTPError{StatusCode: resp.StatusCode, Body: string(respBytes)}
	}

	return respBytes, nil
}

// TimeoutError reports that the app stopped waiting for the helper. It says
// so in plain words and leaves the endpoint URL out of the text, because the
// helper may still be working: the message must not read as a helper failure.
// It unwraps to the transport error, so errors.Is(err, context.DeadlineExceeded)
// still matches for callers that fall back on a timeout.
type TimeoutError struct {
	Path   string
	Budget time.Duration
	Err    error
}

func (e *TimeoutError) Error() string {
	return fmt.Sprintf("the app stopped waiting for the helper: %s did not answer within %s. "+
		"The helper may still be working; try a narrower request or check that it is running and up to date",
		e.Path, e.Budget)
}

func (e *TimeoutError) Unwrap() error { return e.Err }

// timedOut reports a deadline or net timeout, but not a cancellation by the caller.
func timedOut(ctx context.Context, err error) bool {
	if errors.Is(ctx.Err(), context.Canceled) {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr interface{ Timeout() bool }
	return errors.As(err, &netErr) && netErr.Timeout()
}

// GetCapabilities returns authorized capabilities for this token.
func (c *Client) GetCapabilities(ctx context.Context) (*v1.Capabilities, error) {
	bytes, err := c.doRequest(ctx, http.MethodGet, "/v1/capabilities", nil, "")
	if err != nil {
		return nil, err
	}
	var resp v1.Response[v1.Capabilities]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// GetAccounts lists configured accounts.
func (c *Client) GetAccounts(ctx context.Context) ([]v1.AccountSummary, error) {
	bytes, err := c.doRequest(ctx, http.MethodGet, "/v1/accounts", nil, "")
	if err != nil {
		return nil, err
	}
	var resp v1.Response[[]v1.AccountSummary]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// GetAccount retrieves one account's non-secret configuration by ID.
func (c *Client) GetAccount(ctx context.Context, accountID string) (*v1.AccountSummary, error) {
	bytes, err := c.doRequest(ctx, http.MethodGet, "/v1/accounts/"+url.PathEscape(accountID), nil, "")
	if err != nil {
		return nil, err
	}
	var resp v1.Response[v1.AccountSummary]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// GetIdentities lists the account's non-secret sender identities and signatures.
func (c *Client) GetIdentities(ctx context.Context, accountID string) ([]*account.Identity, error) {
	data, err := c.doRequest(ctx, http.MethodGet, "/v1/accounts/"+url.PathEscape(accountID)+"/identities", nil, "")
	if err != nil {
		return nil, err
	}
	var response v1.Response[[]*account.Identity]
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	c.cleanIdentities(response.Data)
	return response.Data, nil
}

// GetGmailSendAs lists a Gmail account's "Send mail as" addresses, read by the
// helper with the account's Google token.
func (c *Client) GetGmailSendAs(ctx context.Context, accountID string) ([]gmail.SendAs, error) {
	data, err := c.doRequest(ctx, http.MethodGet, "/v1/accounts/"+url.PathEscape(accountID)+"/gmail/send-as", nil, "")
	if err != nil {
		return nil, err
	}
	var response v1.Response[[]gmail.SendAs]
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}

// ListAttachments reads bounded metadata for one account-qualified message.
func (c *Client) ListAttachments(ctx context.Context, ref v1.MessageRef) ([]v1.AttachmentSummary, error) {
	data, err := c.doRequest(ctx, http.MethodPost, "/v1/messages/attachments/list", v1.AttachmentListRequest{Ref: ref}, "")
	if err != nil {
		return nil, err
	}
	var response v1.Response[v1.Page[v1.AttachmentSummary]]
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	return response.Data.Items, nil
}

// ReadAttachmentBytes explicitly fetches one account-qualified attachment.
func (c *Client) ReadAttachmentBytes(ctx context.Context, ref v1.MessageRef, attachmentID string) ([]byte, string, error) {
	requestBytes, err := json.Marshal(v1.AttachmentReadRequest{Ref: ref, AttachmentID: attachmentID})
	if err != nil {
		return nil, "", fmt.Errorf("marshal attachment request: %w", err)
	}
	defer clear(requestBytes)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint+"/v1/messages/attachments/read", bytes.NewReader(requestBytes))
	if err != nil {
		return nil, "", fmt.Errorf("create attachment request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+c.token)
	request.Header.Set("Content-Type", "application/json")
	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, "", fmt.Errorf("execute attachment request: %w", err)
	}
	defer response.Body.Close()
	const maxResponseBytes = 50 << 20
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("read attachment response: %w", err)
	}
	if len(data) > maxResponseBytes {
		return nil, "", fmt.Errorf("attachment response exceeds %d bytes", maxResponseBytes)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		var errResponse v1.ErrorResponse
		if json.Unmarshal(data, &errResponse) == nil && errResponse.Error.Code != "" {
			return nil, "", &APIError{StatusCode: response.StatusCode, Fault: v1.NewFault(errResponse.Error.Code, errResponse.Error.Message, errResponse.Error.Retryable, nil)}
		}
		return nil, "", &HTTPError{StatusCode: response.StatusCode, Body: string(data)}
	}
	return data, response.Header.Get("Content-Type"), nil
}

// CreateAccount creates account configuration with an optional password envelope.
func (c *Client) CreateAccount(ctx context.Context, mutation v1.AccountMutation, credentials v1.PasswordCredentialMutation, idempotencyKey string) (*v1.AccountSummary, error) {
	mutation.Credentials = &credentials
	return c.accountMutation(ctx, http.MethodPost, "/v1/accounts", mutation, idempotencyKey)
}

// UpdateAccount changes account configuration with an optional password envelope.
func (c *Client) UpdateAccount(ctx context.Context, accountID string, mutation v1.AccountMutation, credentials v1.PasswordCredentialMutation, idempotencyKey string) (*v1.AccountSummary, error) {
	mutation.Credentials = &credentials
	return c.accountMutation(ctx, http.MethodPut, "/v1/accounts/"+url.PathEscape(accountID), mutation, idempotencyKey)
}

// SetAccountOAuthCredentials sends a one-time OAuth callback package to the helper.
func (c *Client) SetAccountOAuthCredentials(ctx context.Context, accountID string, mutation v1.OAuthCredentialMutation, idempotencyKey string) error {
	_, err := c.doRequest(ctx, http.MethodPost, "/v1/accounts/"+url.PathEscape(accountID)+"/oauth", mutation, idempotencyKey)
	return err
}

// ListDrafts returns the bounded set of drafts for one helper-owned account.
func (c *Client) ListDrafts(ctx context.Context, accountID string) ([]v1.DraftDocument, error) {
	query := url.Values{"accountId": []string{accountID}}
	data, err := c.doRequest(ctx, http.MethodGet, "/v1/drafts?"+query.Encode(), nil, "")
	if err != nil {
		return nil, err
	}
	var response v1.Response[[]v1.DraftDocument]
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	for i := range response.Data {
		c.clean(&response.Data[i].Message.HTMLBody)
	}
	return response.Data, nil
}

// GetDraft returns one account-qualified draft and its compare-and-swap revision.
func (c *Client) GetDraft(ctx context.Context, accountID, draftID string) (*v1.DraftDocument, error) {
	query := url.Values{"accountId": []string{accountID}}
	data, err := c.doRequest(ctx, http.MethodGet, "/v1/drafts/"+url.PathEscape(draftID)+"?"+query.Encode(), nil, "")
	if err != nil {
		return nil, err
	}
	var response v1.Response[v1.DraftDocument]
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	c.clean(&response.Data.Message.HTMLBody)
	return &response.Data, nil
}

// CreateDraft creates a helper-owned draft.
func (c *Client) CreateDraft(ctx context.Context, mutation v1.DraftMutation) (*v1.DraftDocument, error) {
	return c.draftMutation(ctx, http.MethodPost, "/v1/drafts", mutation)
}

// UpdateDraft replaces a draft only when its previously-read revision is current.
func (c *Client) UpdateDraft(ctx context.Context, draftID string, mutation v1.DraftMutation) (*v1.DraftDocument, error) {
	return c.draftMutation(ctx, http.MethodPut, "/v1/drafts/"+url.PathEscape(draftID), mutation)
}

func (c *Client) draftMutation(ctx context.Context, method, path string, mutation v1.DraftMutation) (*v1.DraftDocument, error) {
	data, err := c.doRequest(ctx, method, path, mutation, "")
	if err != nil {
		return nil, err
	}
	var response v1.Response[v1.DraftDocument]
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	c.clean(&response.Data.Message.HTMLBody)
	return &response.Data, nil
}

// DeleteDraft removes one draft only when its revision is current.
func (c *Client) DeleteDraft(ctx context.Context, accountID, draftID, revision string) error {
	query := url.Values{"accountId": []string{accountID}}
	_, err := c.doRequestWithHeaders(ctx, http.MethodDelete, "/v1/drafts/"+url.PathEscape(draftID)+"?"+query.Encode(), nil, "", map[string]string{"If-Match": revision})
	return err
}

// PrepareReply asks the helper to build reply/reply-all/forward context from a cached message.
func (c *Client) PrepareReply(ctx context.Context, request v1.ReplyPreparationRequest) (*smtp.ComposeMessage, error) {
	data, err := c.doRequest(ctx, http.MethodPost, "/v1/replies", request, "")
	if err != nil {
		return nil, err
	}
	var response v1.Response[smtp.ComposeMessage]
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	c.clean(&response.Data.HTMLBody)
	return &response.Data, nil
}

// SendPreparedMessage sends already prepared MIME through the helper exactly once per key.
func (c *Client) SendPreparedMessage(ctx context.Context, request v1.SendRequest, idempotencyKey string) (*v1.SendResponse, error) {
	data, err := c.doRequest(ctx, http.MethodPost, "/v1/send", request, idempotencyKey)
	if err != nil {
		return nil, err
	}
	var response v1.Response[v1.SendResponse]
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	return &response.Data, nil
}

// GetSendReceipt reads the durable result for an existing send idempotency key.
func (c *Client) GetSendReceipt(ctx context.Context, idempotencyKey string) (*v1.SendReceiptLookup, error) {
	data, err := c.doRequest(ctx, http.MethodGet, "/v1/send/receipts/"+url.PathEscape(idempotencyKey), nil, "")
	if err != nil {
		return nil, err
	}
	var response v1.Response[v1.SendReceiptLookup]
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	return &response.Data, nil
}

func (c *Client) accountMutation(ctx context.Context, method, path string, mutation any, idempotencyKey string) (*v1.AccountSummary, error) {
	bytes, err := c.doRequest(ctx, method, path, mutation, idempotencyKey)
	if err != nil {
		return nil, err
	}
	var resp v1.Response[v1.AccountSummary]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// DeleteAccount removes an account and its helper-local credentials.
func (c *Client) DeleteAccount(ctx context.Context, accountID, idempotencyKey string) error {
	_, err := c.doRequest(ctx, http.MethodDelete, "/v1/accounts/"+url.PathEscape(accountID), nil, idempotencyKey)
	return err
}

// SetAccountEnabled updates one account's sync-enabled state.
func (c *Client) SetAccountEnabled(ctx context.Context, accountID string, enabled bool, idempotencyKey string) (*v1.AccountSummary, error) {
	bytes, err := c.doRequest(ctx, http.MethodPatch, "/v1/accounts/"+url.PathEscape(accountID)+"/enabled", v1.AccountEnabledMutation{Enabled: enabled}, idempotencyKey)
	if err != nil {
		return nil, err
	}
	var resp v1.Response[v1.AccountSummary]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// ReorderAccounts applies a complete account order.
func (c *Client) ReorderAccounts(ctx context.Context, ids []string, idempotencyKey string) error {
	_, err := c.doRequest(ctx, http.MethodPut, "/v1/accounts/order", v1.AccountOrderMutation{IDs: ids}, idempotencyKey)
	return err
}

// AddSharedMailbox creates a Microsoft shared mailbox under its primary account.
func (c *Client) AddSharedMailbox(ctx context.Context, mutation v1.SharedMailboxMutation, idempotencyKey string) (*v1.AccountSummary, error) {
	return c.accountMutation(ctx, http.MethodPost, "/v1/accounts/shared-mailboxes", mutation, idempotencyKey)
}

// GetFolders lists folders, optionally filtered by account.
func (c *Client) GetFolders(ctx context.Context, accountID string) ([]v1.FolderSummary, error) {
	path := "/v1/folders"
	if accountID != "" {
		path += "?accountId=" + accountID
	}
	bytes, err := c.doRequest(ctx, http.MethodGet, path, nil, "")
	if err != nil {
		return nil, err
	}
	var resp v1.Response[[]v1.FolderSummary]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// SyncFolders asks the helper to refresh one account's provider folder catalog.
func (c *Client) SyncFolders(ctx context.Context, accountID string) error {
	_, err := c.doRequest(ctx, http.MethodPost, "/v1/folders/sync", v1.FolderSyncRequest{AccountID: accountID}, "")
	return err
}

// SyncMail has the helper get one account's new mail and waits for it. A helper
// from before this only checks the folders.
func (c *Client) SyncMail(ctx context.Context, accountID string) error {
	_, err := c.doRequest(ctx, http.MethodPost, "/v1/folders/sync", v1.FolderSyncRequest{AccountID: accountID, Mail: true}, "")
	return err
}

// RefetchFolder has the helper drop what it downloaded of a folder's mail and
// sync the account.
func (c *Client) RefetchFolder(ctx context.Context, accountID, folderID string) error {
	_, err := c.doRequest(ctx, http.MethodPost, "/v1/folders/refetch", v1.FolderRefetchRequest{AccountID: accountID, FolderID: folderID}, "")
	return err
}

// SearchMailServer has the helper search a folder on its mail server.
func (c *Client) SearchMailServer(ctx context.Context, req v1.ServerSearchRequest) (*sync.IMAPSearchResponse, error) {
	data, err := c.doRequest(ctx, http.MethodPost, "/v1/messages/server-search", req, "")
	if err != nil {
		return nil, err
	}
	var response v1.Response[*sync.IMAPSearchResponse]
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	if response.Data == nil {
		return nil, errors.New("the helper answered the search without results")
	}
	return response.Data, nil
}

// FetchFromMailServer has the helper download a message that a search on the
// mail server found. The answer is without its text.
func (c *Client) FetchFromMailServer(ctx context.Context, req v1.ServerMessageRequest) (*message.Message, error) {
	data, err := c.doRequest(ctx, http.MethodPost, "/v1/messages/server-fetch", req, "")
	if err != nil {
		return nil, err
	}
	var response v1.Response[message.Message]
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	c.clean(&response.Data.BodyHTML)
	return &response.Data, nil
}

// CopyMessages has the helper copy mail to a folder.
func (c *Client) CopyMessages(ctx context.Context, req v1.CopyMessagesRequest) error {
	_, err := c.doRequest(ctx, http.MethodPost, "/v1/messages/copy", req, "")
	return err
}

// DeleteForGood has the helper delete mail for good, on the mail server too.
func (c *Client) DeleteForGood(ctx context.Context, req v1.DeleteMessagesRequest) error {
	_, err := c.doRequest(ctx, http.MethodPost, "/v1/messages/delete", req, "")
	return err
}

// SetFolderSubscription updates one account-qualified provider folder subscription.
func (c *Client) SetFolderSubscription(ctx context.Context, accountID, folderID string, subscribed bool) error {
	subscribedValue := subscribed
	_, err := c.doRequest(ctx, http.MethodPost, "/v1/folders/subscription", v1.FolderSubscriptionRequest{
		AccountID: accountID, FolderID: folderID, Subscribed: &subscribedValue,
	}, "")
	return err
}

// SetAllFolderSubscriptions updates all provider folder subscriptions for an account.
func (c *Client) SetAllFolderSubscriptions(ctx context.Context, accountID string, subscribed bool) error {
	subscribedValue := subscribed
	_, err := c.doRequest(ctx, http.MethodPost, "/v1/folders/subscriptions", v1.FolderSubscriptionsRequest{
		AccountID: accountID, Subscribed: &subscribedValue,
	}, "")
	return err
}

// GetViews lists saved views/virtual folders.
func (c *Client) GetViews(ctx context.Context) ([]v1.ViewSummary, error) {
	bytes, err := c.doRequest(ctx, http.MethodGet, "/v1/views", nil, "")
	if err != nil {
		return nil, err
	}
	var resp v1.Response[[]v1.ViewSummary]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// MutateVirtualFolder performs one helper-owned saved-view operation.
func (c *Client) MutateVirtualFolder(ctx context.Context, req v1.VirtualFolderMutationRequest) error {
	_, err := c.doRequest(ctx, http.MethodPost, "/v1/views/mutations", req, "")
	return err
}

// VirtualFolders lists the complete saved-view definitions held by the service.
func (c *Client) VirtualFolders(ctx context.Context) ([]*virtualfolder.VirtualFolder, error) {
	views, err := c.GetViews(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]*virtualfolder.VirtualFolder, 0, len(views))
	for _, view := range views {
		result = append(result, &virtualfolder.VirtualFolder{
			ID: view.ID, Name: view.Name, OrderIndex: view.OrderIndex, FolderIDs: view.FolderIDs,
			FolderMode: view.FolderMode, ReadStatus: view.ReadStatus, ReplyStatus: view.ReplyStatus,
			StarStatus: view.StarStatus, DateWindow: view.DateWindow, SearchQuery: view.SearchQuery,
			CreatedAt: view.CreatedAt, UpdatedAt: view.UpdatedAt,
		})
	}
	return result, nil
}

// VirtualFolderUnreadCounts returns helper-owned saved-view sidebar counts.
func (c *Client) VirtualFolderUnreadCounts(ctx context.Context) (map[string]int, error) {
	return c.unreadCounts(ctx, "/v1/views/unread-counts")
}

// FolderUnreadCounts returns the unread mail of each folder that has any.
func (c *Client) FolderUnreadCounts(ctx context.Context) (map[string]int, error) {
	return c.unreadCounts(ctx, "/v1/folders/unread-counts")
}

func (c *Client) unreadCounts(ctx context.Context, path string) (map[string]int, error) {
	data, err := c.doRequest(ctx, http.MethodGet, path, nil, "")
	if err != nil {
		return nil, err
	}
	var response v1.Response[map[string]int]
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	if response.Data == nil {
		return map[string]int{}, nil
	}
	return response.Data, nil
}

// CachedVirtualFolderView retrieves the helper-owned, hydrated saved-view cache.
func (c *Client) CachedVirtualFolderView(ctx context.Context, viewID string) (*v1.CachedVirtualFolderView, error) {
	data, err := c.doRequest(ctx, http.MethodGet, "/v1/views/"+url.PathEscape(viewID)+"/cache", nil, "")
	if err != nil {
		return nil, err
	}
	var response v1.Response[v1.CachedVirtualFolderView]
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	return &response.Data, nil
}

// GetFilterRules lists service-owned automatic filter rules.
func (c *Client) GetFilterRules(ctx context.Context) ([]*mailfilter.Rule, error) {
	bytes, err := c.doRequest(ctx, http.MethodGet, "/v1/filters", nil, "")
	if err != nil {
		return nil, err
	}
	var resp v1.Response[[]*mailfilter.Rule]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// MutateFilterRule performs one helper-owned filter-rule operation.
func (c *Client) MutateFilterRule(ctx context.Context, req v1.FilterRuleMutationRequest) error {
	_, err := c.doRequest(ctx, http.MethodPost, "/v1/filters/mutations", req, "")
	return err
}

// WithTimeout returns a copy of the client that keeps the pinned endpoint,
// credential and transport but applies a different per-request budget. The
// receiver is unchanged. Caller cancellation remains authoritative and no
// request is replayed.
func (c *Client) WithTimeout(timeout time.Duration) *Client {
	copy := *c
	httpClient := *c.httpClient
	httpClient.Timeout = timeout
	copy.httpClient = &httpClient
	return &copy
}

// gmailOwnerOperationClient keeps the pinned endpoint/credential/transport but
// allows provider work beyond the connector's two-second health-read timeout.
// Caller cancellation remains authoritative and no request is replayed.
func (c *Client) gmailOwnerOperationClient() *Client {
	return c.WithTimeout(30 * time.Second)
}

// GmailPublication performs one explicit account-owning helper operation.
// The transport never retries this POST. Unknown creates use reconcile instead.
func (c *Client) GmailPublication(ctx context.Context, req v1.GmailPublicationRequest) (v1.GmailPublicationReply, error) {
	data, err := c.gmailOwnerOperationClient().doRequest(ctx, http.MethodPost, "/v1/filters/gmail", req, "")
	if err != nil {
		return v1.GmailPublicationReply{}, err
	}
	var response v1.Response[v1.GmailPublicationReply]
	if err = json.Unmarshal(data, &response); err != nil {
		return v1.GmailPublicationReply{}, err
	}
	return response.Data, nil
}

// GmailConsent advances one explicit helper-owned consent session. It never
// sends a refresh token, verifier, secret or desktop OAuth token to the helper.
func (c *Client) GmailConsent(ctx context.Context, req v1.GmailConsentRequest) (v1.GmailConsentReply, error) {
	data, err := c.gmailOwnerOperationClient().doRequest(ctx, http.MethodPost, "/v1/filters/gmail/consent", req, "")
	if err != nil {
		return v1.GmailConsentReply{}, err
	}
	var response v1.Response[v1.GmailConsentReply]
	if err = json.Unmarshal(data, &response); err != nil {
		return v1.GmailConsentReply{}, err
	}
	return response.Data, nil
}

// GetReplyLaterQueue lists helper-owned Reply Later entries.
func (c *Client) GetReplyLaterQueue(ctx context.Context) ([]replylater.Ref, error) {
	bytes, err := c.doRequest(ctx, http.MethodGet, "/v1/reply-later", nil, "")
	if err != nil {
		return nil, err
	}
	var resp v1.Response[[]replylater.Ref]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// SetReplyLaterMembershipWithKey updates membership using a caller-stable receipt key.
func (c *Client) SetReplyLaterMembershipWithKey(ctx context.Context, ref replylater.Ref, inQueue bool, idempotencyKey string) (*v1.ReplyLaterMutationResponse, error) {
	bytes, err := c.doRequest(ctx, http.MethodPost, "/v1/reply-later/mutations", v1.ReplyLaterMutationRequest{Ref: ref, InQueue: inQueue}, idempotencyKey)
	if err != nil {
		return nil, err
	}
	var resp v1.Response[v1.ReplyLaterMutationResponse]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// GetReadLaterQueue lists helper-owned Read Later membership.
func (c *Client) GetReadLaterQueue(ctx context.Context) ([]triage.Ref, error) {
	bytes, err := c.doRequest(ctx, http.MethodGet, "/v1/triage/read-later", nil, "")
	if err != nil {
		return nil, err
	}
	var resp v1.Response[[]triage.Ref]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// GetQueueFolderCounts tells which folders have mail that is in the queues.
func (c *Client) GetQueueFolderCounts(ctx context.Context) (*v1.QueueFolderCounts, error) {
	data, err := c.doRequest(ctx, http.MethodGet, "/v1/triage/folder-counts", nil, "")
	if err != nil {
		return nil, err
	}
	var resp v1.Response[v1.QueueFolderCounts]
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// SetReadLaterWithKey changes membership using a caller-stable receipt key.
func (c *Client) SetReadLaterWithKey(ctx context.Context, ref triage.Ref, inQueue bool, idempotencyKey string) (*v1.TriageMutationResponse, error) {
	bytes, err := c.doRequest(ctx, http.MethodPost, "/v1/triage/read-later/mutations", v1.ReadLaterMutationRequest{Ref: ref, InQueue: inQueue}, idempotencyKey)
	if err != nil {
		return nil, err
	}
	var resp v1.Response[v1.TriageMutationResponse]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

func (c *Client) SetLaterWithKey(ctx context.Context, ref triage.Ref, inQueue bool, idempotencyKey string) (*v1.TriageMutationResponse, error) {
	bytes, err := c.doRequest(ctx, http.MethodPost, "/v1/triage/later/mutations", v1.ReadLaterMutationRequest{Ref: ref, InQueue: inQueue}, idempotencyKey)
	if err != nil {
		return nil, err
	}
	var resp v1.Response[v1.TriageMutationResponse]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// GetSnoozedConversations lists active helper-owned Snoozes.
func (c *Client) GetSnoozedConversations(ctx context.Context) ([]triage.Ref, error) {
	bytes, err := c.doRequest(ctx, http.MethodGet, "/v1/triage/snoozes", nil, "")
	if err != nil {
		return nil, err
	}
	var resp v1.Response[[]triage.Ref]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// GetReplyReminders lists conversations that came back unanswered. A helper
// without reminders answers 404.
func (c *Client) GetReplyReminders(ctx context.Context) ([]replyreminder.Ref, error) {
	bytes, err := c.doRequest(ctx, http.MethodGet, "/v1/triage/reply-reminders", nil, "")
	if err != nil {
		return nil, err
	}
	var resp v1.Response[[]replyreminder.Ref]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// GetSnoozedCount returns the number of active helper-owned Snoozes.
func (c *Client) GetSnoozedCount(ctx context.Context) (int, error) {
	bytes, err := c.doRequest(ctx, http.MethodGet, "/v1/triage/snoozes/count", nil, "")
	if err != nil {
		return 0, err
	}
	var resp v1.Response[int]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return 0, err
	}
	return resp.Data, nil
}

// SnoozeConversationWithKey updates a helper-owned deadline with a durable receipt key.
func (c *Client) SnoozeConversationWithKey(ctx context.Context, ref triage.Ref, wakeAt, idempotencyKey string) (*v1.TriageMutationResponse, error) {
	bytes, err := c.doRequest(ctx, http.MethodPost, "/v1/triage/snoozes/mutations", v1.SnoozeMutationRequest{Operation: "snooze", Ref: ref, WakeAt: wakeAt}, idempotencyKey)
	if err != nil {
		return nil, err
	}
	var resp v1.Response[v1.TriageMutationResponse]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// UnsnoozeConversationWithKey removes a Snooze using a caller-stable receipt key.
func (c *Client) UnsnoozeConversationWithKey(ctx context.Context, ref triage.Ref, idempotencyKey string) (*v1.TriageMutationResponse, error) {
	bytes, err := c.doRequest(ctx, http.MethodPost, "/v1/triage/snoozes/mutations", v1.SnoozeMutationRequest{Operation: "unsnooze", Ref: ref}, idempotencyKey)
	if err != nil {
		return nil, err
	}
	var resp v1.Response[v1.TriageMutationResponse]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// Search queries messages across a given view scope.
func (c *Client) Search(ctx context.Context, req v1.SearchRequest) (*views.ThreadPage, error) {
	bytes, err := c.doRequest(ctx, http.MethodPost, "/v1/search", req, "")
	if err != nil {
		return nil, err
	}
	var resp v1.Response[views.ThreadPage]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// ListConversations retrieves a bounded header-only page for a folder or all inboxes.
func (c *Client) ListConversations(ctx context.Context, req v1.ConversationListRequest) (*v1.ConversationListPage, error) {
	bytes, err := c.doRequest(ctx, http.MethodPost, "/v1/conversations", req, "")
	if err != nil {
		return nil, err
	}
	var resp v1.Response[v1.ConversationListPage]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// APIError preserves transport status as well as the stable public API fault.
type APIError struct {
	StatusCode int
	Fault      *v1.Fault
}

func (e *APIError) Error() string {
	return fmt.Sprintf("api error (%s): %s", e.Fault.Code, e.Fault.Message)
}
func (e *APIError) Unwrap() error { return e.Fault }

// HTTPError reports a non-2xx response that carried no API error envelope,
// such as a missing route on an older helper.
type HTTPError struct {
	StatusCode int
	Body       string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("api error (http %d): %s", e.StatusCode, e.Body)
}

// IsHTTPNotFound reports whether err is an HTTP 404 without an API envelope,
// the shape a missing route produces. Callers offering features newer than
// the connected helper use it to fall back to older request sequences.
func IsHTTPNotFound(err error) bool {
	var httpErr *HTTPError
	return errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusNotFound
}

// SubscribeEvents streams mailbox change events from GET /v1/events
// (PERF-SC-004), invoking onEvent for each one until the server closes the
// stream, the context is cancelled, or onEvent returns an error. lastEventID
// resumes after a previously seen sequence (Last-Event-ID); the server
// replays what it retained and marks unrecoverable gaps with
// v1.EventResync, on which the caller must re-read state (e.g. via
// BootstrapWorkspace). Reconnect policy belongs to the caller: on a nil or
// retryable error return, reconnect with the last sequence seen.
func (c *Client) SubscribeEvents(ctx context.Context, lastEventID uint64, onEvent func(v1.MailboxEvent) error) error {
	endpoint := strings.TrimRight(c.endpoint, "/") + "/v1/events"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "text/event-stream")
	if lastEventID > 0 {
		req.Header.Set("Last-Event-ID", strconv.FormatUint(lastEventID, 10))
	}
	streamClient := *c.httpClient
	streamClient.Timeout = 0 // context owns stream lifetime; transport limits still apply
	resp, err := streamClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		var errResp v1.ErrorResponse
		if jsonErr := json.Unmarshal(body, &errResp); jsonErr == nil && errResp.Error.Code != "" {
			return fmt.Errorf("api error (%s): %s: %w", errResp.Error.Code, errResp.Error.Message, v1.NewFault(errResp.Error.Code, errResp.Error.Message, errResp.Error.Retryable, nil))
		}
		return &HTTPError{StatusCode: resp.StatusCode, Body: string(body)}
	}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)
	var data strings.Builder
	dispatch := func() error {
		if data.Len() == 0 {
			return nil
		}
		var ev v1.MailboxEvent
		if err := json.Unmarshal([]byte(data.String()), &ev); err != nil {
			data.Reset()
			return fmt.Errorf("decode event: %w", err)
		}
		data.Reset()
		return onEvent(ev)
	}
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case line == "":
			if err := dispatch(); err != nil {
				return err
			}
		case strings.HasPrefix(line, ":"):
			// Heartbeat comment; ignore.
		case strings.HasPrefix(line, "data: "):
			if data.Len() > 0 {
				data.WriteByte(10)
			}
			data.WriteString(strings.TrimPrefix(line, "data: "))
		default:
			// id:/event:/retry: lines: the sequence travels inside the data
			// payload, so only data lines need parsing.
		}
	}
	if err := scanner.Err(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
	return nil
}

// BootstrapWorkspace fetches the one-request startup snapshot
// (PERF-SC-003): accounts, folders, views, unread counts, and the first
// conversation page. Callers running against an older helper without the
// route should fall back to the individual reads when IsHTTPNotFound
// reports the missing route.
func (c *Client) BootstrapWorkspace(ctx context.Context, req v1.WorkspaceBootstrapRequest) (*v1.WorkspaceBootstrapResponse, error) {
	bytes, err := c.doRequest(ctx, http.MethodPost, "/v1/workspace/bootstrap", req, "")
	if err != nil {
		return nil, err
	}
	var resp v1.Response[v1.WorkspaceBootstrapResponse]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// CountConversations returns an exact service-owned count for a supported scope.
func (c *Client) CountConversations(ctx context.Context, req v1.ConversationCountRequest) (int, error) {
	bytes, err := c.doRequest(ctx, http.MethodPost, "/v1/conversations/count", req, "")
	if err != nil {
		return 0, err
	}
	var resp v1.Response[int]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return 0, err
	}
	return resp.Data, nil
}

// SearchUnifiedFolder searches one bounded page of helper-indexed unified-folder headers.
func (c *Client) SearchUnifiedFolder(ctx context.Context, req v1.ConversationSearchRequest) (*v1.ConversationSearchPage, error) {
	bytes, err := c.doRequest(ctx, http.MethodPost, "/v1/conversations/search", req, "")
	if err != nil {
		return nil, err
	}
	var resp v1.Response[v1.ConversationSearchPage]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// ReadThread retrieves thread messages and metadata.
func (c *Client) ReadThread(ctx context.Context, req v1.ThreadReadRequest) (*views.ThreadView, error) {
	bytes, err := c.doRequest(ctx, http.MethodPost, "/v1/threads/read", req, "")
	if err != nil {
		return nil, err
	}
	var resp v1.Response[views.ThreadView]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// ReadThreadContents retrieves a thread with the stored texts of its messages.
// A helper that does not know the request answers without them.
func (c *Client) ReadThreadContents(ctx context.Context, req v1.ThreadReadRequest) (*v1.ThreadWithContents, error) {
	req.IncludeContents = true
	bytes, err := c.doRequest(ctx, http.MethodPost, "/v1/threads/read", req, "")
	if err != nil {
		return nil, err
	}
	var resp v1.Response[v1.ThreadWithContents]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	c.cleanContents(resp.Data.Contents)
	return &resp.Data, nil
}

// GetMessage returns account-qualified message metadata without the body.
func (c *Client) GetMessage(ctx context.Context, accountID, messageID string) (*message.Message, error) {
	query := url.Values{"accountId": []string{accountID}}
	data, err := c.doRequest(ctx, http.MethodGet, "/v1/messages/"+url.PathEscape(messageID)+"/header?"+query.Encode(), nil, "")
	if err != nil {
		return nil, err
	}
	var response v1.Response[message.Message]
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	c.clean(&response.Data.BodyHTML)
	return &response.Data, nil
}

// ReadBody reads or explicitly fetches message body and extracted reply content.
func (c *Client) ReadBody(ctx context.Context, req v1.BodyReadRequest) (*v1.MessageBody, error) {
	bytes, err := c.doRequest(ctx, http.MethodPost, "/v1/messages/body", req, "")
	if err != nil {
		return nil, err
	}
	var resp v1.Response[v1.MessageBody]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	if resp.Data.Original != nil {
		c.clean(&resp.Data.Original.HTML)
	}
	if resp.Data.Message != nil {
		c.clean(&resp.Data.Message.BodyHTML)
	}
	c.cleanBlocks(resp.Data.Extracted)
	return &resp.Data, nil
}

// PersonThreads lists one page of the conversations with an address.
func (c *Client) PersonThreads(ctx context.Context, req v1.PersonThreadsRequest) (*message.PersonThreads, error) {
	return postData[message.PersonThreads](ctx, c, "/v1/people/threads", req)
}

// PersonAttachments lists the attachments of the mail with an address.
func (c *Client) PersonAttachments(ctx context.Context, req v1.PersonAttachmentsRequest) (*message.PersonAttachments, error) {
	return postData[message.PersonAttachments](ctx, c, "/v1/people/attachments", req)
}

func postData[T any](ctx context.Context, c *Client, path string, body any) (*T, error) {
	data, err := c.doRequest(ctx, http.MethodPost, path, body, "")
	if err != nil {
		return nil, err
	}
	var response v1.Response[T]
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	return &response.Data, nil
}

// ReadMessageSource reads a message exactly as it was received.
func (c *Client) ReadMessageSource(ctx context.Context, accountID, messageID string) ([]byte, error) {
	query := url.Values{"accountId": []string{accountID}}
	data, err := c.doRequest(ctx, http.MethodGet, "/v1/messages/"+url.PathEscape(messageID)+"/source?"+query.Encode(), nil, "")
	if err != nil {
		return nil, err
	}
	var response v1.Response[v1.MessageSource]
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	return response.Data.RFC822, nil
}

// MutateAction executes a mutation with an Idempotency-Key.
func (c *Client) MutateAction(ctx context.Context, req v1.ActionRequest, idempotencyKey string) (*v1.ActionResponse, error) {
	bytes, err := c.doRequest(ctx, http.MethodPost, "/v1/actions", req, idempotencyKey)
	if err != nil {
		return nil, err
	}
	var resp v1.Response[v1.ActionResponse]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// ResolveActionTarget validates a UI selection against helper-owned mailbox rows.
func (c *Client) ResolveActionTarget(ctx context.Context, target operations.Target) ([]operations.MessageRef, error) {
	bytes, err := c.doRequest(ctx, http.MethodPost, "/v1/actions/resolve", map[string]any{"target": target}, "")
	if err != nil {
		return nil, err
	}
	var resp v1.Response[v1.ResolvedActionTarget]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	return resp.Data.Messages, nil
}

// GetUndoHistory reads a bounded, privacy-minimal helper-owned operation list.
func (c *Client) GetUndoHistory(ctx context.Context, limit int) ([]v1.ActionUndoSummary, error) {
	path := "/v1/undo/history"
	if limit > 0 {
		path += "?limit=" + url.QueryEscape(fmt.Sprint(limit))
	}
	bytes, err := c.doRequest(ctx, http.MethodGet, path, nil, "")
	if err != nil {
		return nil, err
	}
	var resp v1.Response[[]v1.ActionUndoSummary]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// GetActionEvents reads one bounded page after the authenticated client's cursor.
func (c *Client) GetActionEvents(ctx context.Context, limit int) (v1.ActionEventPage, error) {
	path := "/v1/action-events"
	if limit > 0 {
		path += "?limit=" + url.QueryEscape(fmt.Sprint(limit))
	}
	bytes, err := c.doRequest(ctx, http.MethodGet, path, nil, "")
	if err != nil {
		return v1.ActionEventPage{}, err
	}
	var resp v1.Response[v1.ActionEventPage]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return v1.ActionEventPage{}, err
	}
	return resp.Data, nil
}

// AcknowledgeActionEvents advances the authenticated client's durable cursor.
func (c *Client) AcknowledgeActionEvents(ctx context.Context, sequence int64) error {
	_, err := c.doRequest(ctx, http.MethodPost, "/v1/action-events/ack", struct {
		Sequence int64 `json:"sequence"`
	}{Sequence: sequence}, "")
	return err
}

// UndoLatest asks the helper to atomically claim and reverse its newest action.
func (c *Client) UndoLatest(ctx context.Context, idempotencyKey string) (*v1.ActionUndoResult, error) {
	return c.undo(ctx, "/v1/undo/latest", idempotencyKey)
}

// UndoOperation reverses one helper-owned operation idempotently.
func (c *Client) UndoOperation(ctx context.Context, operationID, idempotencyKey string) (*v1.ActionUndoResult, error) {
	if strings.TrimSpace(operationID) == "" {
		return nil, fmt.Errorf("operation ID is required")
	}
	return c.undo(ctx, "/v1/undo/operations/"+url.PathEscape(operationID), idempotencyKey)
}

func (c *Client) undo(ctx context.Context, path, idempotencyKey string) (*v1.ActionUndoResult, error) {
	bytes, err := c.doRequest(ctx, http.MethodPost, path, struct{}{}, idempotencyKey)
	if err != nil {
		return nil, err
	}
	var resp v1.Response[v1.ActionUndoResult]
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// ============================================================================
// Remote contacts surface (contacts.read / contacts.write / contacts.manage)
// ============================================================================

func (c *Client) contactsGet(ctx context.Context, path string, out any) error {
	bytes, err := c.doRequest(ctx, http.MethodGet, path, nil, "")
	if err != nil {
		return err
	}
	return json.Unmarshal(bytes, out)
}

func (c *Client) contactsPost(ctx context.Context, path string, body any, idempotencyKey string, out any) error {
	bytes, err := c.doRequest(ctx, http.MethodPost, path, body, idempotencyKey)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(bytes, out)
}

// SearchContacts searches the helper's local contact database (synced
// sources, saved/collected addresses, vCards). Never authorizes Contacts or
// refreshes Mail credentials.
func (c *Client) SearchContacts(ctx context.Context, query string, limit int) ([]v1.ContactSearchResult, error) {
	var resp v1.Response[[]v1.ContactSearchResult]
	if err := c.contactsPost(ctx, "/v1/contacts/search", v1.ContactsSearchRequest{Query: query, Limit: limit}, "", &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// SuggestSender asks the helper which account a new message to these
// recipients should come from; nil when none of them is known.
func (c *Client) SuggestSender(ctx context.Context, recipients []string) (*contact.SenderSuggestion, error) {
	var resp v1.Response[*contact.SenderSuggestion]
	if err := c.contactsPost(ctx, "/v1/contacts/sender-suggestion", v1.ContactsSenderRequest{Recipients: recipients}, "", &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// ListLegacyContacts lists legacy recipient contacts for autocomplete.
func (c *Client) ListLegacyContacts(ctx context.Context, limit int) ([]v1.ContactSearchResult, error) {
	var resp v1.Response[[]v1.ContactSearchResult]
	if err := c.contactsPost(ctx, "/v1/contacts/legacy/list", v1.ContactsListLegacyRequest{Limit: limit}, "", &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// GetLegacyContact returns one legacy contact by ID (email).
func (c *Client) GetLegacyContact(ctx context.Context, id string) (*v1.ContactSearchResult, error) {
	var resp v1.Response[*v1.ContactSearchResult]
	if err := c.contactsPost(ctx, "/v1/contacts/legacy/get", v1.ContactsGetLegacyRequest{ID: id}, "", &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// GetContactPhotos returns inline contact photos for the given emails.
func (c *Client) GetContactPhotos(ctx context.Context, emails []string) ([]contact.ContactPhoto, error) {
	var resp v1.Response[[]contact.ContactPhoto]
	if err := c.contactsPost(ctx, "/v1/contacts/photos", v1.ContactsPhotosRequest{Emails: emails}, "", &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// GetAccountProfilePhotos returns profile photos for authenticated Google
// mail accounts.
func (c *Client) GetAccountProfilePhotos(ctx context.Context, emails []string) ([]contact.ContactPhoto, error) {
	var resp v1.Response[[]contact.ContactPhoto]
	if err := c.contactsPost(ctx, "/v1/contacts/account-photos", v1.ContactsPhotosRequest{Emails: emails}, "", &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// BrowseContacts lists contacts for the Contacts extension browse UI.
func (c *Client) BrowseContacts(ctx context.Context, query, sourceID string, limit, offset int) ([]coreapi.Contact, error) {
	var resp v1.Response[[]coreapi.Contact]
	if err := c.contactsPost(ctx, "/v1/contacts/browse", v1.ContactsBrowseRequest{Query: query, SourceID: sourceID, Limit: limit, Offset: offset}, "", &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// GetContactDetail returns one unified contact by ID or email.
func (c *Client) GetContactDetail(ctx context.Context, id string) (*coreapi.Contact, error) {
	var resp v1.Response[*coreapi.Contact]
	if err := c.contactsPost(ctx, "/v1/contacts/detail", v1.ContactsDetailRequest{ID: id}, "", &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// ListContactSources returns the configured contact sources.
func (c *Client) ListContactSources(ctx context.Context) ([]v1.ContactsSourceInfo, error) {
	var resp v1.Response[[]v1.ContactsSourceInfo]
	if err := c.contactsGet(ctx, "/v1/contacts/sources", &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// ListContactAddressbooks lists addressbooks on the unified contacts surface.
func (c *Client) ListContactAddressbooks(ctx context.Context, sourceID string) ([]v1.ContactsAddressbookInfo, error) {
	var resp v1.Response[[]v1.ContactsAddressbookInfo]
	if err := c.contactsPost(ctx, "/v1/contacts/addressbooks", v1.ContactsAddressbooksRequest{SourceID: sourceID}, "", &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// ListContactSourceAddressbooks lists the synced addressbooks of a CardDAV source.
func (c *Client) ListContactSourceAddressbooks(ctx context.Context, sourceID string) ([]v1.ContactsSourceAddressbook, error) {
	var resp v1.Response[[]v1.ContactsSourceAddressbook]
	if err := c.contactsPost(ctx, "/v1/contacts/source-addressbooks", v1.ContactsAddressbooksRequest{SourceID: sourceID}, "", &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// ListContactLinkedAccounts lists email accounts linkable to contact sources
// ("google" or "custom-oauth").
func (c *Client) ListContactLinkedAccounts(ctx context.Context, kind string) ([]v1.ContactsLinkedAccount, error) {
	var resp v1.Response[[]v1.ContactsLinkedAccount]
	if err := c.contactsPost(ctx, "/v1/contacts/linked-accounts", v1.ContactsLinkedAccountsRequest{Kind: kind}, "", &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// MutateContact runs one idempotent contact mutation (contacts.write).
func (c *Client) MutateContact(ctx context.Context, mutation v1.ContactsMutationRequest, idempotencyKey string) (*v1.ContactsMutationResponse, error) {
	var resp v1.Response[*v1.ContactsMutationResponse]
	if err := c.contactsPost(ctx, "/v1/contacts/mutations", mutation, idempotencyKey, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// DiscoverContactAddressbooks discovers addressbooks on a CardDAV server
// (contacts.manage). With AccountID set it uses the account's OAuth token
// (custom OIDC unified grant).
func (c *Client) DiscoverContactAddressbooks(ctx context.Context, req v1.ContactsDiscoverRequest) ([]v1.ContactsDiscoveredAddressbook, error) {
	var resp v1.Response[[]v1.ContactsDiscoveredAddressbook]
	path := "/v1/contacts/sources/discover"
	if req.AccountID != "" {
		path = "/v1/contacts/sources/discover-oauth"
	}
	if err := c.contactsPost(ctx, path, req, "", &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// MutateContactSource creates, updates or deletes a contact source
// (contacts.manage), idempotently.
func (c *Client) MutateContactSource(ctx context.Context, req v1.ContactsSourceMutationRequest, idempotencyKey string) (*v1.ContactsSourceInfo, error) {
	var resp v1.Response[*v1.ContactsSourceInfo]
	if err := c.contactsPost(ctx, "/v1/contacts/sources/mutations", req, idempotencyKey, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// SaveContactAuthorization persists the outcome of a desktop-run OAuth
// consent flow for a contact source (contacts.manage), idempotently.
func (c *Client) SaveContactAuthorization(ctx context.Context, req v1.ContactsAuthorizationRequest, idempotencyKey string) (*v1.ContactsSourceInfo, error) {
	var resp v1.Response[*v1.ContactsSourceInfo]
	if err := c.contactsPost(ctx, "/v1/contacts/sources/authorization", req, idempotencyKey, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// SetFolderVisibility updates the mailbox-owned display preference.
func (c *Client) SetFolderVisibility(ctx context.Context, req v1.FolderVisibilityRequest) error {
	_, err := c.doRequest(ctx, http.MethodPost, "/v1/folders/visibility", req, "")
	return err
}

// NotificationFolders lists the folders marked as notifications (#448).
func (c *Client) NotificationFolders(ctx context.Context) ([]v1.NotificationFolder, error) {
	data, err := c.doRequest(ctx, http.MethodGet, "/v1/folders/notification", nil, "")
	if err != nil {
		return nil, err
	}
	var response v1.Response[[]v1.NotificationFolder]
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, fmt.Errorf("decode notification folders: %w", err)
	}
	return response.Data, nil
}

// SetNotificationFolders marks or unmarks an account's folders as notifications.
func (c *Client) SetNotificationFolders(ctx context.Context, req v1.NotificationFolderRequest) error {
	_, err := c.doRequest(ctx, http.MethodPost, "/v1/folders/notification", req, "")
	return err
}

// EvaluateFilterRule executes helper-owned preview, header lookup, or explicit application.
func (c *Client) EvaluateFilterRule(ctx context.Context, req v1.FilterRuleMutationRequest, result any) error {
	data, err := c.doRequest(ctx, http.MethodPost, "/v1/filters/evaluate", req, "")
	if err != nil {
		return err
	}
	var response v1.Response[json.RawMessage]
	if err := json.Unmarshal(data, &response); err != nil {
		return err
	}
	return json.Unmarshal(response.Data, result)
}

// ScheduleSend queues a prepared message on the helper (Send later). The
// idempotency key must be a UUID; it becomes the job ID, so retrying the same
// call never queues a second message.
func (c *Client) ScheduleSend(ctx context.Context, request v1.ScheduledSendRequest, idempotencyKey string) (*v1.ScheduledSendStatus, error) {
	return c.scheduledSend(ctx, http.MethodPost, "/v1/scheduled-sends", request, idempotencyKey)
}

// ListScheduledSends returns the scheduled sends queued through the API.
func (c *Client) ListScheduledSends(ctx context.Context) ([]v1.ScheduledSendStatus, error) {
	data, err := c.doRequest(ctx, http.MethodGet, "/v1/scheduled-sends", nil, "")
	if err != nil {
		return nil, err
	}
	var response v1.Response[v1.ScheduledSendList]
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	return response.Data.Items, nil
}

// GetScheduledSend reads one scheduled send.
func (c *Client) GetScheduledSend(ctx context.Context, id string) (*v1.ScheduledSendStatus, error) {
	return c.scheduledSend(ctx, http.MethodGet, "/v1/scheduled-sends/"+url.PathEscape(id), nil, "")
}

// GetScheduledSendContent reads the message of a pending scheduled send.
func (c *Client) GetScheduledSendContent(ctx context.Context, id string) (*v1.ScheduledSendContent, error) {
	data, err := c.doRequest(ctx, http.MethodGet, "/v1/scheduled-sends/"+url.PathEscape(id)+"/content", nil, "")
	if err != nil {
		return nil, err
	}
	var response v1.Response[v1.ScheduledSendContent]
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	return &response.Data, nil
}

// CancelScheduledSend cancels a pending scheduled send.
func (c *Client) CancelScheduledSend(ctx context.Context, id string) (*v1.ScheduledSendStatus, error) {
	return c.scheduledSend(ctx, http.MethodPost, "/v1/scheduled-sends/"+url.PathEscape(id)+"/cancel", nil, "")
}

// RescheduleScheduledSend moves a pending scheduled send; dueAt needs an explicit zone.
func (c *Client) RescheduleScheduledSend(ctx context.Context, id string, dueAt time.Time) (*v1.ScheduledSendStatus, error) {
	return c.scheduledSend(ctx, http.MethodPost, "/v1/scheduled-sends/"+url.PathEscape(id)+"/reschedule", v1.ScheduledSendReschedule{DueAt: dueAt.Format(time.RFC3339)}, "")
}

func (c *Client) scheduledSend(ctx context.Context, method, path string, body any, idempotencyKey string) (*v1.ScheduledSendStatus, error) {
	data, err := c.doRequest(ctx, method, path, body, idempotencyKey)
	if err != nil {
		return nil, err
	}
	var response v1.Response[v1.ScheduledSendStatus]
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	return &response.Data, nil
}

// CreateIdentity adds a sender address to a helper-owned account.
func (c *Client) CreateIdentity(ctx context.Context, accountID string, config account.IdentityConfig, idempotencyKey string) (*account.Identity, error) {
	return c.identityMutation(ctx, http.MethodPost, "/v1/accounts/"+url.PathEscape(accountID)+"/identities", config, idempotencyKey)
}

// UpdateIdentity changes one sender address of a helper-owned account.
func (c *Client) UpdateIdentity(ctx context.Context, accountID, identityID string, config account.IdentityConfig, idempotencyKey string) (*account.Identity, error) {
	return c.identityMutation(ctx, http.MethodPut, "/v1/accounts/"+url.PathEscape(accountID)+"/identities/"+url.PathEscape(identityID), config, idempotencyKey)
}

// DeleteIdentity removes a sender address; the default one cannot be removed.
func (c *Client) DeleteIdentity(ctx context.Context, accountID, identityID, idempotencyKey string) error {
	_, err := c.doRequest(ctx, http.MethodDelete, "/v1/accounts/"+url.PathEscape(accountID)+"/identities/"+url.PathEscape(identityID), nil, idempotencyKey)
	return err
}

// SetDefaultIdentity makes one sender address the account's default.
func (c *Client) SetDefaultIdentity(ctx context.Context, accountID, identityID, idempotencyKey string) error {
	_, err := c.doRequest(ctx, http.MethodPut, "/v1/accounts/"+url.PathEscape(accountID)+"/identities/"+url.PathEscape(identityID)+"/default", nil, idempotencyKey)
	return err
}

func (c *Client) identityMutation(ctx context.Context, method, path string, config account.IdentityConfig, idempotencyKey string) (*account.Identity, error) {
	data, err := c.doRequest(ctx, method, path, config, idempotencyKey)
	if err != nil {
		return nil, err
	}
	var resp v1.Response[account.Identity]
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, err
	}
	c.clean(&resp.Data.SignatureHTML)
	return &resp.Data, nil
}

// NewPhoneCode makes the helper's one-time code for a phone, replacing any
// earlier one.
func (c *Client) NewPhoneCode(ctx context.Context) (*v1.PhoneCode, error) {
	data, err := c.doRequest(ctx, http.MethodPost, "/v1/phones/code", nil, "")
	if err != nil {
		return nil, err
	}
	var response v1.Response[v1.PhoneCode]
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	return &response.Data, nil
}

// ListPhones returns the phones that can schedule mail through the helper.
func (c *Client) ListPhones(ctx context.Context) ([]v1.Phone, error) {
	data, err := c.doRequest(ctx, http.MethodGet, "/v1/phones", nil, "")
	if err != nil {
		return nil, err
	}
	var response v1.Response[v1.PhoneList]
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	return response.Data.Items, nil
}

// RemovePhone ends a phone's access.
func (c *Client) RemovePhone(ctx context.Context, id string) error {
	_, err := c.doRequest(ctx, http.MethodDelete, "/v1/phones/"+url.PathEscape(id), nil, "")
	return err
}
