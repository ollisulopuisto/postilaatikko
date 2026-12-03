package sendlaterservice

import (
	"testing"
	"time"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/scheduledsend"
)

func at(h int) time.Time { return time.Date(2026, 12, 4, h, 0, 0, 0, time.UTC) }

func legacy(id, state string, due time.Time) scheduledsend.ClientJob {
	return scheduledsend.ClientJob{ID: id, State: state, DueAt: due, UpdatedAt: due, Subject: "s-" + id}
}

func remote(id, state string, due time.Time) v1.ScheduledSendStatus {
	return v1.ScheduledSendStatus{ID: id, State: state, DueAt: due, UpdatedAt: due}
}

func ids(jobs []scheduledsend.ClientJob) []string {
	out := make([]string, len(jobs))
	for i, j := range jobs {
		out[i] = j.ID
	}
	return out
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestMergePageSortsByDueTimeAcrossBothSources(t *testing.T) {
	local := []scheduledsend.ClientJob{legacy("l1", "queued", at(9)), legacy("l2", "queued", at(13))}
	svc := []v1.ScheduledSendStatus{remote("s1", "queued", at(11)), remote("s2", "retry", at(8))}
	jobs, total := MergePage(local, svc, "", false, 10, 0)
	if want := []string{"s2", "l1", "s1", "l2"}; !equal(ids(jobs), want) || total != 4 {
		t.Fatalf("got %v total %d, want %v total 4", ids(jobs), total, want)
	}
	if jobs[0].Transport != TransportService || jobs[1].Transport != "" {
		t.Fatalf("transport not kept: %+v %+v", jobs[0], jobs[1])
	}
}

func TestMergePagePagesAfterMerging(t *testing.T) {
	local := []scheduledsend.ClientJob{legacy("l1", "queued", at(9)), legacy("l2", "queued", at(13))}
	svc := []v1.ScheduledSendStatus{remote("s1", "queued", at(11)), remote("s2", "queued", at(8))}
	jobs, total := MergePage(local, svc, "", false, 2, 1)
	if want := []string{"l1", "s1"}; !equal(ids(jobs), want) || total != 4 {
		t.Fatalf("got %v total %d, want %v total 4", ids(jobs), total, want)
	}
	jobs, _ = MergePage(local, svc, "", false, 2, 10)
	if len(jobs) != 0 {
		t.Fatalf("offset past the end returned %v", ids(jobs))
	}
}

func TestMergePageHistorySplitsSentAndCancelled(t *testing.T) {
	local := []scheduledsend.ClientJob{legacy("l1", "sent", at(9))}
	svc := []v1.ScheduledSendStatus{remote("s1", "queued", at(11)), remote("s2", "cancelled", at(12)), remote("s3", "sent", at(10)), remote("s4", "failed", at(7))}
	active, total := MergePage(nil, svc, "", false, 10, 0)
	if want := []string{"s4", "s1"}; !equal(ids(active), want) || total != 2 {
		t.Fatalf("active got %v total %d, want %v", ids(active), total, want)
	}
	hist, total := MergePage(local, svc, "", true, 10, 0)
	if want := []string{"s2", "s3", "l1"}; !equal(ids(hist), want) || total != 3 {
		t.Fatalf("history got %v total %d, want %v", ids(hist), total, want)
	}
}

func TestMergePageKeepsLegacyJobWhenIDsCollide(t *testing.T) {
	jobs, total := MergePage([]scheduledsend.ClientJob{legacy("x", "queued", at(9))}, []v1.ScheduledSendStatus{remote("x", "queued", at(9))}, "", false, 10, 0)
	if total != 1 || jobs[0].Subject != "s-x" {
		t.Fatalf("duplicate not collapsed onto the legacy job: %+v", jobs)
	}
}

func TestMergePageFiltersServiceJobsByKnownAccount(t *testing.T) {
	mine := remote("a", "queued", at(9))
	mine.AccountID = "acc1"
	other := remote("b", "queued", at(10))
	other.AccountID = "acc2"
	unknown := remote("c", "queued", at(11))
	all := []v1.ScheduledSendStatus{mine, other, unknown}
	jobs, total := MergePage(nil, all, "acc1", false, 10, 0)
	if want := []string{"a", "c"}; !equal(ids(jobs), want) || total != 2 {
		t.Fatalf("got %v total %d, want %v", ids(jobs), total, want)
	}
	every, _ := MergePage(nil, all, "", false, 10, 0)
	if len(every) != 3 {
		t.Fatalf("no account filter should keep all, got %v", ids(every))
	}
}
