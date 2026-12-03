package scheduledsend

import (
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
)

func localStore(t *testing.T) *Store {
	t.Helper()
	helper, err := GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(filepath.Join(t.TempDir(), "queue"), helper)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func localDelivery(due time.Time) Delivery {
	return Delivery{
		AccountID: "any-account", From: "sender@example.com", To: []string{"recipient@example.com"}, DueAt: due,
		RFC822: []byte("From: sender@example.com\r\nTo: recipient@example.com\r\nMessage-ID: <local@example.com>\r\nSubject: Local\r\n\r\nBody\r\n"),
	}
}

func TestLocalScheduleListCancelRoundTrip(t *testing.T) {
	ctx := context.Background()
	store := localStore(t)
	id := uuid.NewString()
	status, err := store.ScheduleLocal(ctx, id, localDelivery(time.Now().Add(time.Hour)))
	if err != nil || status.State != Queued || status.Revision != 1 {
		t.Fatalf("schedule = %+v, %v", status, err)
	}
	list, err := store.ListLocal(ctx, 10, 0)
	if err != nil || len(list) != 1 || list[0].ID != id {
		t.Fatalf("list = %+v, %v", list, err)
	}
	cancelled, err := store.CancelLocal(ctx, id)
	if err != nil || cancelled.State != Cancelled || cancelled.Revision != 2 {
		t.Fatalf("cancel = %+v, %v", cancelled, err)
	}
	again, err := store.CancelLocal(ctx, id)
	if err != nil || again.State != Cancelled || again.Revision != 2 {
		t.Fatalf("second cancel = %+v, %v", again, err)
	}
	if _, err := store.RescheduleLocal(ctx, id, time.Now().Add(2*time.Hour)); !errors.Is(err, ErrNotScheduled) {
		t.Fatalf("reschedule cancelled job: %v", err)
	}
}

func TestLocalScheduleIsIdempotentAndRejectsReusedID(t *testing.T) {
	ctx := context.Background()
	store := localStore(t)
	id := uuid.NewString()
	due := time.Now().Add(time.Hour).Truncate(time.Second)
	first, err := store.ScheduleLocal(ctx, id, localDelivery(due))
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.ScheduleLocal(ctx, id, localDelivery(due))
	if err != nil || second.Revision != first.Revision || second.State != Queued {
		t.Fatalf("replay = %+v, %v", second, err)
	}
	different := localDelivery(due)
	different.To = []string{"other@example.com"}
	if _, err := store.ScheduleLocal(ctx, id, different); !errors.Is(err, ErrJobExists) {
		t.Fatalf("reused ID: %v", err)
	}
	if list, _ := store.ListLocal(ctx, 10, 0); len(list) != 1 {
		t.Fatalf("expected one job, got %d", len(list))
	}
}

func TestLocalRescheduleMovesDueTime(t *testing.T) {
	ctx := context.Background()
	store := localStore(t)
	id := uuid.NewString()
	if _, err := store.ScheduleLocal(ctx, id, localDelivery(time.Now().Add(time.Hour))); err != nil {
		t.Fatal(err)
	}
	due := time.Now().Add(3 * time.Hour).Truncate(time.Millisecond)
	status, err := store.RescheduleLocal(ctx, id, due)
	if err != nil || status.Revision != 2 || !status.DueAt.Equal(due) || status.State != Queued {
		t.Fatalf("reschedule = %+v, %v", status, err)
	}
}

func TestLocalJobsAreSeparateFromPairedClients(t *testing.T) {
	ctx := context.Background()
	helper, _ := GenerateIdentity()
	client, _ := GenerateIdentity()
	store, err := OpenStore(filepath.Join(t.TempDir(), "queue"), helper)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.PairClient(ctx, client.PublicKey(), Permissions{Senders: []SenderPermission{{AccountID: "test-account", From: "sender@example.com"}}}); err != nil {
		t.Fatal(err)
	}
	command := baselineCommand()
	if _, err := store.Accept(ctx, baselineSeal(t, command, client, helper)); err != nil {
		t.Fatal(err)
	}
	if list, _ := store.ListLocal(ctx, 10, 0); len(list) != 0 {
		t.Fatalf("legacy job leaked into local list: %+v", list)
	}
	if _, err := store.GetLocal(ctx, command.JobID); err == nil {
		t.Fatal("legacy job readable as local")
	}
	if _, err := store.CancelLocal(ctx, command.JobID); err == nil {
		t.Fatal("legacy job cancellable as local")
	}
}

func TestLocalScheduleRequiresValidDelivery(t *testing.T) {
	store := localStore(t)
	bad := localDelivery(time.Now().Add(time.Hour))
	bad.To = nil
	if _, err := store.ScheduleLocal(context.Background(), uuid.NewString(), bad); err == nil {
		t.Fatal("delivery without recipients accepted")
	}
	if _, err := store.ScheduleLocal(context.Background(), "not-a-uuid", localDelivery(time.Now().Add(time.Hour))); err == nil {
		t.Fatal("non-UUID job accepted")
	}
}

func TestLocalJobIsSentAtDueTime(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	store := localStore(t)
	var delivered atomic.Int32
	worker := &Worker{Store: store, Transport: baselineTransport(func(_ context.Context, d Delivery) error {
		if d.AccountID == "any-account" {
			delivered.Add(1)
		}
		return nil
	})}
	id := uuid.NewString()
	if _, err := store.ScheduleLocal(ctx, id, localDelivery(time.Now().Add(2*time.Second))); err != nil {
		t.Fatal(err)
	}
	if processed, err := worker.ProcessNext(ctx); err != nil || processed {
		t.Fatalf("job processed before due time: %v %v", processed, err)
	}
	time.Sleep(2200 * time.Millisecond)
	if processed, err := worker.ProcessNext(ctx); err != nil || !processed {
		t.Fatalf("due job not processed: %v %v", processed, err)
	}
	status, err := store.GetLocal(ctx, id)
	if err != nil || status.State != Sent || delivered.Load() != 1 {
		t.Fatalf("status = %+v, %v, delivered=%d", status, err, delivered.Load())
	}
}

func TestLocalCancelAfterSendReportsDeliveryStarted(t *testing.T) {
	ctx := context.Background()
	store := localStore(t)
	worker := &Worker{Store: store, Transport: baselineTransport(func(context.Context, Delivery) error { return nil })}
	id := uuid.NewString()
	due := time.Now().Add(-time.Minute)
	if _, err := store.ScheduleLocal(ctx, id, localDelivery(due)); err != nil {
		t.Fatal(err)
	}
	if processed, err := worker.ProcessNext(ctx); err != nil || !processed {
		t.Fatalf("not processed: %v %v", processed, err)
	}
	if _, err := store.CancelLocal(ctx, id); !errors.Is(err, ErrDeliveryStarted) {
		t.Fatalf("cancel after send: %v", err)
	}
	if _, err := store.RescheduleLocal(ctx, id, time.Now().Add(time.Hour)); !errors.Is(err, ErrDeliveryStarted) {
		t.Fatalf("reschedule after send: %v", err)
	}
	status, err := store.ScheduleLocal(ctx, id, localDelivery(due))
	if err != nil || status.State != Sent {
		t.Fatalf("replay after send = %+v, %v", status, err)
	}
}

func TestClientStoreHasReportsOnlyKnownJobs(t *testing.T) {
	store, err := OpenClientStore(filepath.Join(t.TempDir(), "client"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	has, err := store.Has(context.Background(), uuid.NewString())
	if err != nil || has {
		t.Fatalf("Has(unknown) = %v, %v", has, err)
	}
}
