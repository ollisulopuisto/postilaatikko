package scheduledsend

import (
	"context"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// deliverDue schedules raw, makes it due and returns the bytes handed over.
func deliverDue(t *testing.T, raw string, repeat *Repeat, results ...error) []string {
	t.Helper()
	ctx := context.Background()
	store := localStore(t)
	delivery := localDelivery(time.Now().Add(time.Hour))
	delivery.RFC822, delivery.Repeat = []byte(raw), repeat
	id := uuid.NewString()
	if _, err := store.ScheduleLocal(ctx, id, delivery); err != nil {
		t.Fatal(err)
	}
	var sent []string
	worker := Worker{Store: store, Transport: baselineTransport(func(_ context.Context, d Delivery) error {
		sent = append(sent, string(d.RFC822))
		return results[len(sent)-1]
	})}
	for range results {
		if _, err := store.db.Exec("UPDATE jobs SET next_attempt = 0 WHERE id = ?", id); err != nil {
			t.Fatal(err)
		}
		if processed, err := worker.ProcessNext(ctx); err != nil || !processed {
			t.Fatalf("process: %v %v", processed, err)
		}
	}
	return sent
}

func headerOf(t *testing.T, raw string) mail.Header {
	t.Helper()
	message, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return message.Header
}

func checkSentNow(t *testing.T, raw string) {
	t.Helper()
	header := headerOf(t, raw)
	if len(header["Date"]) != 1 {
		t.Fatalf("want one Date header, got %q", header["Date"])
	}
	date, err := header.Date()
	if err != nil {
		t.Fatal(err)
	}
	if age := time.Since(date); age < -time.Second || age > time.Minute {
		t.Fatalf("Date is %s, want the time of sending", header.Get("Date"))
	}
}

const signedMail = "From: sender@example.com\r\nTo: recipient@example.com\r\nDate: Mon, 02 Nov 2026\r\n 21:00:00 +0530\r\nMessage-ID: <once@example.com>\r\nSubject: Good\r\n morning\r\nMIME-Version: 1.0\r\n" +
	"Content-Type: multipart/signed; protocol=\"application/pgp-signature\"; boundary=b\r\n"

const signedBody = "\r\n--b\r\nContent-Type: message/rfc822\r\n\r\nDate: Sun, 01 Nov 2026 08:00:00 +0200\r\nSubject: Inner\r\n\r\nHi\r\n--b\r\nContent-Type: application/pgp-signature\r\n\r\nsig\r\n--b--\r\n"

func TestScheduledMailIsDatedWhenItIsSent(t *testing.T) {
	sent := deliverDue(t, signedMail+signedBody, nil, nil)[0]
	checkSentNow(t, sent)
	header := headerOf(t, sent)
	if got := header.Get("Date"); !strings.HasSuffix(got, " +0530") {
		t.Errorf("Date %q does not keep the sender's time zone", got)
	}
	if got := header["Message-Id"]; len(got) != 1 || got[0] != "<once@example.com>" {
		t.Errorf("Message-ID changed: %q", got)
	}
	if !strings.Contains(sent, "Subject: Good\r\n morning\r\n") {
		t.Errorf("other headers changed: %q", sent)
	}
	if !strings.HasSuffix(sent, "\r\n"+signedBody) {
		t.Errorf("signed content changed: %q", sent)
	}
}

func TestRetriedMailIsDatedAndKeepsItsMessageID(t *testing.T) {
	sent := deliverDue(t, signedMail+signedBody, nil, &DeliveryError{Kind: SafeRetry}, nil)
	for _, raw := range sent {
		checkSentNow(t, raw)
		if got := headerOf(t, raw).Get("Message-Id"); got != "<once@example.com>" {
			t.Errorf("Message-ID = %q", got)
		}
	}
}

func TestRepeatedMailIsDatedWhenItIsSent(t *testing.T) {
	sent := deliverDue(t, signedMail+signedBody, &Repeat{Unit: "day", Every: 1, Zone: "Asia/Tokyo"}, nil, nil)
	for run, raw := range sent {
		checkSentNow(t, raw)
		if got := headerOf(t, raw).Get("Date"); !strings.HasSuffix(got, " +0900") {
			t.Errorf("run %d: Date %q is not in the schedule's time zone", run, got)
		}
	}
}

func TestMailWithoutADateGetsOne(t *testing.T) {
	checkSentNow(t, deliverDue(t, "From: sender@example.com\r\nTo: recipient@example.com\r\nMessage-ID: <x@example.com>\r\n\r\nBody\r\n", nil, nil)[0])
}

func TestDateOfMailWithBareLineFeeds(t *testing.T) {
	raw := "From: sender@example.com\nTo: recipient@example.com\nDate: Mon, 02 Nov 2026 09:00:00 +0200\nMessage-ID: <x@example.com>\n\nOne\r\n\r\nDate: two\n"
	sent := deliverDue(t, raw, nil, nil)[0]
	checkSentNow(t, sent)
	if !strings.HasSuffix(sent, "\n\nOne\r\n\r\nDate: two\n") {
		t.Errorf("body changed: %q", sent)
	}
}
