package alwayson

import (
	"context"
	"fmt"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
)

// SetFolderVisibility changes the helper-owned local preference. Refresh is
// synchronous so a failed catch-up is never reported as successful.
func (r *SyncRuntime) SetFolderVisibility(ctx context.Context, accountID string, ids []string, hidden, refresh bool) error {
	if hidden && refresh {
		return fmt.Errorf("cannot refresh hidden folders")
	}
	if r == nil || r.folders == nil || r.syncEngine == nil {
		return fmt.Errorf("mailbox runtime is not open")
	}
	if err := r.syncEngine.SetFolderVisibility(ctx, accountID, ids, hidden); err != nil {
		return err
	}
	r.publishChange(v1.EventFoldersChanged, accountID, "")
	if refresh {
		acc, err := r.accounts.Get(accountID)
		if err != nil {
			return err
		}
		if acc == nil {
			return fmt.Errorf("account not found")
		}
		for _, id := range ids {
			if err := r.syncEngine.SyncMessages(ctx, accountID, id, acc.SyncPeriodDays, false); err != nil {
				return fmt.Errorf("folder shown, but refresh failed: %w", err)
			}
		}
	}
	return nil
}

// NotificationFolders lists the folders marked as notifications (#448).
func (r *SyncRuntime) NotificationFolders(context.Context) ([]v1.NotificationFolder, error) {
	if r == nil || r.folders == nil {
		return nil, fmt.Errorf("mailbox runtime is not open")
	}
	marks, err := r.folders.NotificationFolders()
	if err != nil {
		return nil, err
	}
	out := make([]v1.NotificationFolder, 0, len(marks))
	for _, mark := range marks {
		out = append(out, v1.NotificationFolder{AccountID: mark.AccountID, FolderID: mark.FolderID})
	}
	return out, nil
}

// SetNotificationFolders marks or unmarks an account's folders as
// notifications and tells desktops that folder views changed.
func (r *SyncRuntime) SetNotificationFolders(_ context.Context, accountID string, ids []string, notification bool) error {
	if r == nil || r.folders == nil {
		return fmt.Errorf("mailbox runtime is not open")
	}
	if err := r.folders.SetNotificationFolders(accountID, ids, notification); err != nil {
		return err
	}
	r.publishChange(v1.EventFoldersChanged, accountID, "")
	return nil
}
