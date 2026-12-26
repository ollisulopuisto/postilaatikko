package app

// Wails-facing wrappers around internal/drafthistory. See that package for
// the semantics: branching undo tree, content-hash deduped states, no
// automatic pruning; lifetime/clear policy wired separately.

import (
	"encoding/base64"
	"fmt"

	"github.com/ollisulopuisto/postilaatikko/internal/drafthistory"
)

// draftHistoryStore keeps the steps with the mail, or on this computer when the
// mail is on another one: a step per edit is too much to send.
func (a *App) draftHistoryStore() *drafthistory.Store {
	if a.remoteServiceMode {
		return drafthistory.NewStore(a.deviceDB.DB)
	}
	return drafthistory.NewStore(a.db.DB)
}

// DraftHistoryCommit stores one accepted composer edit and returns its node ID.
func (a *App) DraftHistoryCommit(draftKey, parentID, label, payload string) (string, error) {
	return a.draftHistoryStore().Commit(draftKey, parentID, label, payload)
}

// DraftHistoryTree returns the draft's full branch structure and head.
func (a *App) DraftHistoryTree(draftKey string) (*drafthistory.Tree, error) {
	return a.draftHistoryStore().Tree(draftKey)
}

// DraftHistoryState returns the composer state payload stored at a node.
func (a *App) DraftHistoryState(nodeID string) (string, error) {
	return a.draftHistoryStore().State(nodeID)
}

// DraftHistoryCheckout moves the head to an existing node (undo/redo/goto).
func (a *App) DraftHistoryCheckout(draftKey, nodeID string) error {
	return a.draftHistoryStore().Checkout(draftKey, nodeID)
}

// ClearDraftHistory deletes a draft's whole tree. Wired to actual send and
// explicit draft discard only; cancelling a pending send preserves history.
func (a *App) ClearDraftHistory(draftKey string) error {
	return a.draftHistoryStore().Clear(draftKey)
}

// MoveDraftHistory re-keys a tree when an unsaved draft first gets a real
// draft ID, keeping pre-save states reachable. See store.Move semantics.
func (a *App) MoveDraftHistory(oldKey, newKey string) error {
	return a.draftHistoryStore().Move(oldKey, newKey)
}

func (c *ComposerApp) DraftHistoryCommit(draftKey, parentID, label, payload string) (string, error) {
	return callParentValue[string](c, "DraftHistoryCommit", draftKey, parentID, label, payload)
}

func (c *ComposerApp) DraftHistoryTree(draftKey string) (*drafthistory.Tree, error) {
	return callParentValue[*drafthistory.Tree](c, "DraftHistoryTree", draftKey)
}

func (c *ComposerApp) DraftHistoryState(nodeID string) (string, error) {
	return callParentValue[string](c, "DraftHistoryState", nodeID)
}

func (c *ComposerApp) DraftHistoryCheckout(draftKey, nodeID string) error {
	_, err := c.callParent("DraftHistoryCheckout", draftKey, nodeID)
	return err
}

func (c *ComposerApp) ClearDraftHistory(draftKey string) error {
	_, err := c.callParent("ClearDraftHistory", draftKey)
	return err
}

func (c *ComposerApp) MoveDraftHistory(oldKey, newKey string) error {
	_, err := c.callParent("MoveDraftHistory", oldKey, newKey)
	return err
}

// PutDraftAttachmentBlob stores attachment content (base64 over Wails RPC to
// avoid pathologically slow number-array JSON) addressed by its SHA-256.
func putDraftAttachmentBlob(store *drafthistory.Store, name, mime, contentBase64 string) (string, error) {
	content, err := base64.StdEncoding.DecodeString(contentBase64)
	if err != nil {
		return "", fmt.Errorf("draft attachment: invalid base64: %w", err)
	}
	return store.PutBlob(name, mime, content)
}

func (a *App) PutDraftAttachmentBlob(name, mime, contentBase64 string) (string, error) {
	return putDraftAttachmentBlob(a.draftHistoryStore(), name, mime, contentBase64)
}

// DraftAttachmentBlob is the composer-facing representation of a stored draft attachment.
// Content remains base64 text over Wails RPC to avoid large JSON number arrays.
type DraftAttachmentBlob struct {
	Hash    string `json:"hash"`
	Name    string `json:"name"`
	Mime    string `json:"mime"`
	Size    int64  `json:"size"`
	Content string `json:"content"`
}

func getDraftAttachmentBlob(store *drafthistory.Store, hash string) (*DraftAttachmentBlob, error) {
	blob, err := store.GetBlob(hash)
	if err != nil {
		return nil, err
	}
	return &DraftAttachmentBlob{
		Hash:    blob.Hash,
		Name:    blob.Name,
		Mime:    blob.Mime,
		Size:    blob.Size,
		Content: base64.StdEncoding.EncodeToString(blob.Content),
	}, nil
}

func (a *App) GetDraftAttachmentBlob(hash string) (*DraftAttachmentBlob, error) {
	return getDraftAttachmentBlob(a.draftHistoryStore(), hash)
}

// DraftHistoryCommitBlobs is DraftHistoryCommit plus attachment membership.
func (a *App) DraftHistoryCommitBlobs(draftKey, parentID, label, payload string, blobHashes []string) (string, error) {
	return a.draftHistoryStore().CommitBlobs(draftKey, parentID, label, payload, blobHashes)
}

func (c *ComposerApp) PutDraftAttachmentBlob(name, mime, contentBase64 string) (string, error) {
	return callParentValue[string](c, "PutDraftAttachmentBlob", name, mime, contentBase64)
}

func (c *ComposerApp) GetDraftAttachmentBlob(hash string) (*DraftAttachmentBlob, error) {
	return callParentValue[*DraftAttachmentBlob](c, "GetDraftAttachmentBlob", hash)
}

func (c *ComposerApp) DraftHistoryCommitBlobs(draftKey, parentID, label, payload string, blobHashes []string) (string, error) {
	return callParentValue[string](c, "DraftHistoryCommitBlobs", draftKey, parentID, label, payload, blobHashes)
}
