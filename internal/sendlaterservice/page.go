package sendlaterservice

import (
	"sort"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/scheduledsend"
)

// IsHistory reports whether a state belongs on the history view.
func IsHistory(state string) bool { return state == "sent" || state == "cancelled" }

// MergePage joins the legacy Studio jobs with the jobs held by the mailbox
// service and returns one page of the result with the merged total. Paging
// happens after the merge. The active view is sorted by due time, the history
// view by last update (newest first), the same order the legacy list uses.
// legacy must already be filtered to the same view (active or history). A
// service job whose ID is also in legacy is dropped, so the legacy record wins.
// With a non-empty accountID, a service job known to belong to another account
// is left out; one with no account (the helper reports it only while pending)
// is kept.
func MergePage(legacy []scheduledsend.ClientJob, service []v1.ScheduledSendStatus, accountID string, history bool, limit, offset int) ([]scheduledsend.ClientJob, int) {
	seen := make(map[string]bool, len(legacy))
	merged := make([]scheduledsend.ClientJob, 0, len(legacy)+len(service))
	for _, job := range legacy {
		seen[job.ID] = true
		merged = append(merged, job)
	}
	for _, status := range service {
		if seen[status.ID] || IsHistory(status.State) != history {
			continue
		}
		job := JobFromStatus(status)
		if accountID != "" && job.AccountID != "" && job.AccountID != accountID {
			continue
		}
		merged = append(merged, job)
	}
	sort.SliceStable(merged, func(i, j int) bool {
		a, b := merged[i], merged[j]
		if history {
			if !a.UpdatedAt.Equal(b.UpdatedAt) {
				return a.UpdatedAt.After(b.UpdatedAt)
			}
		} else if !a.DueAt.Equal(b.DueAt) {
			return a.DueAt.Before(b.DueAt)
		}
		return a.ID < b.ID
	})
	total := len(merged)
	if offset >= total || limit < 1 {
		return []scheduledsend.ClientJob{}, total
	}
	end := min(offset+limit, total)
	return merged[offset:end], total
}
