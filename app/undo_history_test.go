package app

import (
	"context"
	"errors"
	"testing"

	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
)

func TestUndoHistoryKeepsWhatCanNoLongerBeUndone(t *testing.T) {
	rows := []v1.ActionUndoSummary{
		{OperationID: "running", Action: v1.ActionArchive, State: "processing", UndoState: "unavailable"},
		{OperationID: "changed", Action: v1.ActionMove, State: "sent", UndoState: "available", Blocked: v1.UndoBlockedChanged, Destination: "Work", Mails: []v1.ActionHistoryMail{{Subject: "Hello", From: "Aino"}}},
		{OperationID: "undone", Action: v1.ActionTrash, State: "sent", UndoState: "undone"},
		{OperationID: "expired", Action: v1.ActionStar, State: "sent", UndoState: "expired"},
	}
	var failure error
	a := &App{ctx: context.Background(), mailboxService: &mailboxServiceConnector{
		client:          automationclient.New(automationclient.Config{Endpoint: "http://127.0.0.1:1", Token: "test"}),
		statusFunc:      func(context.Context) MailboxServiceStatus { return MailboxServiceStatus{Connected: true} },
		undoHistoryFunc: func(context.Context, int) ([]v1.ActionUndoSummary, error) { return rows, failure },
	}}
	got, err := a.GetUndoHistory(100)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].OperationID != "changed" || got[1].UndoState != "undone" || got[2].UndoState != "expired" {
		t.Fatalf("history = %+v", got)
	}
	if got[0].Blocked != "changed" || got[0].Destination != "Work" || len(got[0].Mails) != 1 || got[0].Mails[0].From != "Aino" {
		t.Fatalf("the details are lost: %+v", got[0])
	}
	failure = errors.New("away")
	if _, err := a.GetUndoHistory(100); err == nil {
		t.Fatal("a history that could not be read must not look empty")
	}
}
