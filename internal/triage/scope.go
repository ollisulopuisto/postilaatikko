package triage

import (
	"github.com/ollisulopuisto/postilaatikko/internal/account"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"strings"
)

// DefaultFolderScope resolves the real folders used by the cross-account
// triage view. Excluded system folders honor explicit account mappings. All
// Mail is omitted because including it would reintroduce archived copies.
// ScopeOptions narrows All folders (scope presets, #448): AccountID keeps one
// account, Quiet leaves out notification folders and their subfolders.
type ScopeOptions struct {
	AccountID string
	Quiet     bool
}

// ParseScopeType reads a unified folder type: "triage", "triage:quiet",
// "triage@<account>" or "triage@<account>:quiet". The list API keeps its
// shape; the preset travels in the folder type.
func ParseScopeType(folderType string) (ScopeOptions, bool) {
	rest, ok := strings.CutPrefix(folderType, "triage")
	if !ok {
		return ScopeOptions{}, false
	}
	var opts ScopeOptions
	if quiet, found := strings.CutSuffix(rest, ":quiet"); found {
		opts.Quiet, rest = true, quiet
	}
	if rest == "" {
		return opts, true
	}
	account, ok := strings.CutPrefix(rest, "@")
	if !ok || account == "" || strings.ContainsAny(account, ":@") {
		return ScopeOptions{}, false
	}
	opts.AccountID = account
	return opts, true
}

// DefaultFolderScope is All folders with no preset.
func DefaultFolderScope(accounts *account.Store, folders *folder.Store) ([]*folder.Folder, error) {
	return FolderScope(accounts, folders, ScopeOptions{})
}

// FolderScope lists the folders All folders covers under a preset.
func FolderScope(accounts *account.Store, folders *folder.Store, opts ScopeOptions) ([]*folder.Folder, error) {
	list, err := accounts.List()
	if err != nil {
		return nil, err
	}
	result := []*folder.Folder{}
	notification := map[string]bool{}
	if opts.Quiet {
		if notification, err = folders.NotificationFolderIDs(); err != nil {
			return nil, err
		}
	}
	for _, acc := range list {
		if acc == nil || !acc.Enabled || (opts.AccountID != "" && acc.ID != opts.AccountID) {
			continue
		}
		items, err := folders.List(acc.ID)
		if err != nil {
			return nil, err
		}
		excluded := map[string]bool{}
		for _, kind := range []folder.Type{folder.TypeSpam, folder.TypeSent, folder.TypeDrafts, folder.TypeArchive, folder.TypeTrash, folder.TypeAll} {
			path := acc.GetFolderMapping(string(kind))
			for _, item := range items {
				if item.Type == kind || (path != "" && item.Path == path) {
					excluded[item.ID] = true
				}
			}
		}
		// Hidden ancestors also hide their descendants from aggregate triage.
		for _, item := range items {
			if item.Hidden || (opts.Quiet && notification[item.ID]) {
				excluded[item.ID] = true
			}
		}
		for changed := true; changed; {
			changed = false
			for _, item := range items {
				if !excluded[item.ID] && excluded[item.ParentID] {
					excluded[item.ID] = true
					changed = true
				}
			}
		}
		for _, item := range items {
			if !excluded[item.ID] {
				result = append(result, item)
			}
		}
	}
	return result, nil
}
