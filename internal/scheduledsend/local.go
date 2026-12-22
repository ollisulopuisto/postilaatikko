package scheduledsend

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"net/mail"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ErrJobExists means the job ID was already used for a different delivery.
var ErrJobExists = errors.New("scheduled job ID was already used for a different message")

// ErrNotScheduled means the job is cancelled or has no schedulable payload.
var ErrNotScheduled = errors.New("scheduled job is not an active schedule")

// The local methods let the helper's authenticated mailbox API queue work
// through the same encrypted store and worker as the legacy Studio channel.
// Commands are sealed with the helper's own identity, so payloads stay
// encrypted at rest. The API layer authorizes callers by capability.

// EnsureLocalClient registers the helper's own identity as a local submitter.
func (s *Store) EnsureLocalClient(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO paired_clients(public_key, permissions) VALUES(?, ?)
		ON CONFLICT(public_key) DO UPDATE SET permissions = excluded.permissions`,
		s.helper.PublicKey().String(), []byte(`{"senders":[],"local":true}`))
	return err
}

func (s *Store) submitLocal(ctx context.Context, command Command) (Status, error) {
	if err := s.EnsureLocalClient(ctx); err != nil {
		return Status{}, err
	}
	encoded, err := SealCommand(command, s.helper, s.helper.PublicKey())
	if err != nil {
		return Status{}, err
	}
	return s.Accept(ctx, encoded)
}

// localCommand returns the stored command of a locally submitted job.
func (s *Store) localCommand(ctx context.Context, id string) (Command, error) {
	var owner string
	var state State
	var envelope []byte
	if err := s.db.QueryRowContext(ctx, "SELECT client_key, state, envelope FROM jobs WHERE id = ?", id).Scan(&owner, &state, &envelope); err != nil {
		return Command{}, err
	}
	if owner != s.helper.PublicKey().String() {
		return Command{}, sql.ErrNoRows
	}
	// Delivered payloads are dropped from the queue, so report the state
	// instead of failing to open an envelope that no longer exists.
	if state == Sending || state == Sent || state == Unknown {
		return Command{}, ErrDeliveryStarted
	}
	command, _, err := OpenCommand(envelope, s.helper)
	return command, err
}

// ScheduleLocal queues a delivery under a caller-chosen job UUID. Repeating
// the same call with an identical delivery returns the existing status.
func (s *Store) ScheduleLocal(ctx context.Context, jobID string, delivery Delivery) (Status, error) {
	if _, err := uuid.Parse(jobID); err != nil {
		return Status{}, errors.New("scheduled job requires a UUID")
	}
	if err := delivery.validate(); err != nil {
		return Status{}, err
	}
	existing, err := s.localCommand(ctx, jobID)
	switch {
	case err == nil:
		defer func() {
			if existing.Delivery != nil {
				clear(existing.Delivery.RFC822)
			}
		}()
		if existing.Action == "schedule" && existing.Revision == 1 && sameDelivery(*existing.Delivery, delivery) {
			return s.GetStatus(ctx, jobID)
		}
		return Status{}, ErrJobExists
	case errors.Is(err, ErrDeliveryStarted):
		// The payload is gone after delivery; a retry of the same key reads
		// the outcome instead of failing.
		return s.GetStatus(ctx, jobID)
	case errors.Is(err, sql.ErrNoRows):
	default:
		return Status{}, err
	}
	return s.submitLocal(ctx, Command{Version: ProtocolVersion, JobID: jobID, Revision: 1, Action: "schedule", Delivery: &delivery})
}

func sameDelivery(a, b Delivery) bool {
	if a.AccountID != b.AccountID || a.From != b.From || a.GmailThreadID != b.GmailThreadID || !a.DueAt.Equal(b.DueAt) ||
		!bytes.Equal(a.RFC822, b.RFC822) || len(a.To) != len(b.To) || (a.Repeat == nil) != (b.Repeat == nil) {
		return false
	}
	for i := range a.To {
		if a.To[i] != b.To[i] {
			return false
		}
	}
	if a.Repeat != nil {
		x, y := *a.Repeat, *b.Repeat
		if x.Unit != y.Unit || x.Every != y.Every || x.Zone != y.Zone || x.Count != y.Count || (x.Until == nil) != (y.Until == nil) ||
			(x.Until != nil && !x.Until.Equal(*y.Until)) {
			return false
		}
	}
	return true
}

// CancelLocal cancels a locally submitted job. It returns ErrDeliveryStarted
// once the worker has claimed the job.
func (s *Store) CancelLocal(ctx context.Context, jobID string) (Status, error) {
	current, err := s.localCommand(ctx, jobID)
	if err != nil {
		return Status{}, err
	}
	if current.Delivery != nil {
		clear(current.Delivery.RFC822)
	}
	if current.Action == "cancel" {
		return s.GetStatus(ctx, jobID)
	}
	return s.submitLocal(ctx, Command{Version: ProtocolVersion, JobID: jobID, Revision: current.Revision + 1, Action: "cancel"})
}

// RescheduleLocal moves a pending job to a new due time.
func (s *Store) RescheduleLocal(ctx context.Context, jobID string, due time.Time) (Status, error) {
	current, err := s.localCommand(ctx, jobID)
	if err != nil {
		return Status{}, err
	}
	if current.Action != "schedule" || current.Delivery == nil {
		return Status{}, ErrNotScheduled
	}
	defer clear(current.Delivery.RFC822)
	next := *current.Delivery
	next.DueAt = due
	return s.submitLocal(ctx, Command{Version: ProtocolVersion, JobID: jobID, Revision: current.Revision + 1, Action: "schedule", Delivery: &next})
}

// GetLocal returns a locally submitted job's status; other clients' jobs read
// as not found.
func (s *Store) GetLocal(ctx context.Context, jobID string) (Status, error) {
	var owner string
	if err := s.db.QueryRowContext(ctx, "SELECT client_key FROM jobs WHERE id = ?", jobID).Scan(&owner); err != nil {
		return Status{}, err
	}
	if owner != s.helper.PublicKey().String() {
		return Status{}, sql.ErrNoRows
	}
	return s.GetStatus(ctx, jobID)
}

// ListLocal pages locally submitted jobs, most recently updated first.
func (s *Store) ListLocal(ctx context.Context, limit, offset int) ([]Status, error) {
	if limit < 1 || limit > 100 || offset < 0 {
		return nil, errors.New("queue page requires limit 1..100 and nonnegative offset")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, revision, state, due_at, attempts, code, updated_at FROM jobs
		WHERE client_key = ? ORDER BY updated_at DESC, id LIMIT ? OFFSET ?`, s.helper.PublicKey().String(), limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	statuses := make([]Status, 0, limit)
	for rows.Next() {
		status, err := scanStatus(rows)
		if err != nil {
			return nil, err
		}
		statuses = append(statuses, status)
	}
	return statuses, rows.Err()
}

// PendingMeta is what the helper can tell about a job that has not been
// delivered yet. It is read from the sealed payload on demand and never stored
// separately, so it vanishes with the payload once the job is sent or cancelled.
type PendingMeta struct {
	AccountID string
	Preview   Preview
	// ReplyTo holds the Message-IDs of the thread the message answers.
	ReplyTo []string
}

// PendingMetaLocal returns the account, sender, recipients and subject of a
// locally submitted job that is still queued or waiting to retry. It reports
// false for every other state, for cancel tombstones and for other clients' jobs.
func (s *Store) PendingMetaLocal(ctx context.Context, jobID string) (PendingMeta, bool, error) {
	delivery, ok, err := s.PendingDeliveryLocal(ctx, jobID)
	if err != nil || !ok {
		return PendingMeta{}, false, err
	}
	defer clear(delivery.RFC822)
	preview, err := deliveryPreview(delivery)
	if err != nil {
		return PendingMeta{}, false, nil
	}
	return PendingMeta{AccountID: delivery.AccountID, Preview: preview, ReplyTo: replyTo(delivery.RFC822)}, true, nil
}

// maxReplyTo bounds the thread references reported for one job.
const maxReplyTo = 50

// replyTo reads References and In-Reply-To, oldest first. In a long thread the
// newest references are kept: they are the likeliest to be on screen.
func replyTo(raw []byte) []string {
	message, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	var ids []string
	for _, field := range strings.Fields(message.Header.Get("References") + " " + message.Header.Get("In-Reply-To")) {
		id := strings.Trim(field, "<>,")
		if id != "" && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids[max(0, len(ids)-maxReplyTo):]
}

// PendingDeliveryLocal opens a locally submitted job that is still queued or
// waiting to retry, for its owner to read. The caller clears the message.
func (s *Store) PendingDeliveryLocal(ctx context.Context, jobID string) (*Delivery, bool, error) {
	var owner string
	var state State
	var envelope []byte
	err := s.db.QueryRowContext(ctx, "SELECT client_key, state, envelope FROM jobs WHERE id = ?", jobID).Scan(&owner, &state, &envelope)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if owner != s.helper.PublicKey().String() || (state != Queued && state != Retry) {
		return nil, false, nil
	}
	command, _, err := OpenCommand(envelope, s.helper)
	if err != nil || command.Action != "schedule" || command.Delivery == nil {
		return nil, false, nil
	}
	return command.Delivery, true, nil
}
