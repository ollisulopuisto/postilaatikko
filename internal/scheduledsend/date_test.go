package scheduledsend

import (
	"context"
	"net/mail"
	"strings"
	"testing"
	"time"
)

func TestSentAtChangesOnlyTheDateHeader(t *testing.T) {
	at := time.Date(2026, 12, 29, 6, 0, 0, 0, time.UTC)
	for _, tc := range []struct{ name, raw, want string }{
		{
			"keeps the offset and every other byte",
			"From: a@example.com\r\nX-Date: old\r\nDate: Mon, 28 Dec 2026 21:31:00 +0200\r\nSubject: Hi\r\n\tfolded\r\n\r\nDate: body\r\n",
			"From: a@example.com\r\nX-Date: old\r\nDate: Tue, 29 Dec 2026 08:00:00 +0200\r\nSubject: Hi\r\n\tfolded\r\n\r\nDate: body\r\n",
		},
		{
			"replaces a folded date",
			"date:\n Mon, 28 Dec 2026 21:31:00 +0000\nSubject: Hi\n\nBody\n",
			"Date: Tue, 29 Dec 2026 06:00:00 +0000\nSubject: Hi\n\nBody\n",
		},
		{"leaves a message without a date", "Subject: Hi\r\n\r\nDate: body\r\n", "Subject: Hi\r\n\r\nDate: body\r\n"},
		{"uses UTC when the date is unreadable", "Date: soon\r\n\r\nBody", "Date: Tue, 29 Dec 2026 06:00:00 +0000\r\n\r\nBody"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := string(sentAt([]byte(tc.raw), at)); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestScheduledMessageCarriesTheTimeItIsSent(t *testing.T) {
	ctx := context.Background()
	store, client, helper := baselineQueue(t)
	command := baselineCommand()
	const written = "Date: Mon, 02 Nov 2026 09:00:00 +0200\r\n"
	command.Delivery.RFC822 = append([]byte(written), command.Delivery.RFC822...)
	original := string(command.Delivery.RFC822)
	if _, err := store.Accept(ctx, baselineSeal(t, command, client, helper)); err != nil {
		t.Fatal(err)
	}
	before := time.Now().Truncate(time.Second)
	delivered := ""
	worker := Worker{Store: store, Transport: baselineTransport(func(_ context.Context, d Delivery) error {
		delivered = string(d.RFC822)
		return nil
	})}
	if processed, err := worker.ProcessNext(ctx); err != nil || !processed {
		t.Fatalf("process: %v, %v", processed, err)
	}
	message, err := mail.ReadMessage(strings.NewReader(delivered))
	if err != nil {
		t.Fatal(err)
	}
	sent, err := message.Header.Date()
	if err != nil {
		t.Fatal(err)
	}
	if sent.Before(before) || sent.After(time.Now()) {
		t.Fatalf("Date is %v, want the time of delivery", sent)
	}
	if _, rest, _ := strings.Cut(delivered, "\r\n"); rest != strings.TrimPrefix(original, written) {
		t.Fatal("more than the date changed")
	}
}
