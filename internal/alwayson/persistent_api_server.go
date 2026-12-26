package alwayson

import (
	"context"
	"errors"

	"github.com/ollisulopuisto/postilaatikko/internal/automation"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// NewPersistentMailboxAPIServer composes the API with grants stored in the
// database already owned by this runtime.
func (r *SyncRuntime) NewPersistentMailboxAPIServer(config automation.ServerConfig) (*automation.Server, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("always-on runtime is not open")
	}
	if config.TokenStore != nil {
		return nil, errors.New("persistent mailbox API manages its token store")
	}
	config.TokenStore = automation.NewSQLiteTokenStore(r.db)
	return r.NewMailboxAPIServer(config)
}

// RegisterAPIClient creates a device grant in the helper's persistent token
// store. Pairing uses it to issue a desktop's grant after a valid claim.
func (r *SyncRuntime) RegisterAPIClient(name string, capabilities []v1.Capability) (*automation.ClientGrant, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("always-on runtime is not open")
	}
	return automation.NewSQLiteTokenStore(r.db).RegisterClient(name, capabilities)
}

// OptimizeQueryPlanner refreshes SQLite planner statistics for the helper's
// database (see database.DB.OptimizeQueryPlanner).
func (r *SyncRuntime) OptimizeQueryPlanner() (bool, error) {
	if r == nil || r.db == nil {
		return false, errors.New("always-on runtime is not open")
	}
	return r.db.OptimizeQueryPlanner()
}

// RebuildDirtySummaries refreshes up to max dirty conversation summaries
// (message.Store.RebuildDirtySummaries).
func (r *SyncRuntime) RebuildDirtySummaries(ctx context.Context, max int) (int, error) {
	if r == nil || r.db == nil {
		return 0, errors.New("always-on runtime is not open")
	}
	return message.NewStore(r.db).RebuildDirtySummaries(ctx, max)
}

// ClearLeftoverSummaries takes conversations whose mail is gone off the lists,
// once (message.Store.ClearLeftoverSummaries).
func (r *SyncRuntime) ClearLeftoverSummaries(ctx context.Context) (int, error) {
	if r == nil || r.db == nil {
		return 0, errors.New("always-on runtime is not open")
	}
	return message.NewStore(r.db).ClearLeftoverSummaries(ctx)
}

// CheckSummaryDrift samples conversation summaries against their messages
// (message.Store.CheckSummaryDrift).
func (r *SyncRuntime) CheckSummaryDrift(ctx context.Context, sample, folderSample int) (message.SummaryDriftReport, error) {
	if r == nil || r.db == nil {
		return message.SummaryDriftReport{}, errors.New("always-on runtime is not open")
	}
	return message.NewStore(r.db).CheckSummaryDrift(ctx, sample, folderSample)
}
