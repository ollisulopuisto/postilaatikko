package app

import (
	"testing"
	"time"
)

// Reply and forward headers show the original's time in the reader's zone,
// not the UTC the helper stores.
func TestCitationDateUsesLocalZone(t *testing.T) {
	helsinki, err := time.LoadLocation("Europe/Helsinki")
	if err != nil {
		t.Skip(err)
	}
	prev := time.Local
	time.Local = helsinki
	defer func() { time.Local = prev }()
	got := citationDate(time.Date(2026, 12, 5, 10, 22, 56, 0, time.UTC))
	if got != "Sat, Dec 5 2026 at 12:22:56 PM EET" {
		t.Fatalf("citationDate = %q", got)
	}
}
