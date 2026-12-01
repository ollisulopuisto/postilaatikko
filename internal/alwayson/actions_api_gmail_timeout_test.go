package alwayson

import (
	"context"
	"strings"
	"testing"
)

func TestGmailMoveErrorNamesDeadline(t *testing.T) {
	err := gmailMoveError(context.DeadlineExceeded)
	if err == nil || !strings.Contains(err.Error(), "busy or slow") {
		t.Fatalf("deadline must give a clear error, got %v", err)
	}
	if gmailMoveError(nil) != nil {
		t.Fatal("nil must stay nil")
	}
}
