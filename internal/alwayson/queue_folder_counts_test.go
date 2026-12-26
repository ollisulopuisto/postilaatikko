package alwayson

import (
	"reflect"
	"testing"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/replylater"
	"github.com/ollisulopuisto/postilaatikko/internal/triage"
)

func TestQueueFolderCounts(t *testing.T) {
	db, ops := deletionStore(t)
	r := ops.runtime
	r.triage, r.replyLater = triage.NewStore(db), replylater.NewStore(db)
	if _, err := db.Exec(`INSERT INTO messages(id,account_id,folder_id,uid,thread_id) VALUES('m1','a','in',1,'t1'),('m2','a','in',2,'t2'),('m3','b','theirs',1,'t1'),('m4','a','in',3,'not queued')`); err != nil {
		t.Fatal(err)
	}
	for _, ref := range []triage.Ref{{AccountID: "a", ConversationID: "t1"}, {AccountID: "a", ConversationID: "t2"}, {AccountID: "b", ConversationID: "t1"}} {
		if _, err := r.triage.SetReadLater(ref, true); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.replyLater.Add(replylater.Ref{AccountID: "a", ConversationID: "t2"}); err != nil {
		t.Fatal(err)
	}
	got, err := r.GetQueueFolderCounts()
	want := &v1.QueueFolderCounts{ReadLater: map[string]map[string]int{"a": {"in": 2}, "b": {"theirs": 1}}, ReplyLater: map[string]map[string]int{"a": {"in": 1}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("counts %+v (%v)", got, err)
	}
}
