package backend

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func repeatingICS(uid, start, rule string) string {
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//t//t//EN\r\nBEGIN:VEVENT\r\nUID:" + uid + "\r\nDTSTAMP:20260101T000000Z\r\nDTSTART:" +
		start + "\r\nDURATION:PT1M\r\nRRULE:" + rule + "\r\nSUMMARY:x\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
}

func repeatingEvent(t *testing.T, start, rule string) Event {
	t.Helper()
	at, err := time.Parse("20060102T150405Z", start)
	if err != nil {
		t.Fatal(err)
	}
	return Event{DTStartUnix: at.Unix(), DTEndUnix: at.Unix() + 60, RRuleText: rule, TZName: "UTC", ICSBlob: repeatingICS("x", start, rule)}
}

// Rules that would keep the app busy for minutes, fill its memory or crash it.
// Calendar servers add invitations by themselves, so a stranger can send them.
var hostileRules = map[string][2]string{
	"every second":         {"20261130T000000Z", "FREQ=SECONDLY"},
	"every minute since":   {"19700101T000000Z", "FREQ=MINUTELY"},
	"Easter out of range":  {"20200101T000000Z", "FREQ=YEARLY;BYEASTER=999"},
	"a day that never is":  {"20200101T000000Z", "FREQ=SECONDLY;BYMONTH=2;BYMONTHDAY=30"},
	"a huge step in years": {"20200101T000000Z", "FREQ=YEARLY;INTERVAL=2000000000"},
}

func TestExpandInRangeRefusesHostileRules(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for name, c := range hostileRules {
		t.Run(name, func(t *testing.T) {
			started := time.Now()
			got, err := ExpandInRange(repeatingEvent(t, c[0], c[1]), nil, from, from.AddDate(0, 0, 7))
			if err == nil {
				t.Errorf("expanded to %d instances", len(got))
			}
			t.Log(time.Since(started))
		})
	}
}

func TestExpandInRangeKeepsOrdinarySeries(t *testing.T) {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		start, rule string
		want        int
	}{
		{"19700101T080000Z", "FREQ=DAILY", 365},
		{"20150101T000000Z", "FREQ=HOURLY", 8761},
		{"19900101T080000Z", "FREQ=YEARLY;BYMONTH=6;BYDAY=3SA", 1},
	} {
		got, err := ExpandInRange(repeatingEvent(t, c.start, c.rule), nil, from, from.AddDate(1, 0, 0))
		if err != nil || len(got) != c.want {
			t.Errorf("%s: %d instances, %v; want %d", c.rule, len(got), err, c.want)
		}
	}
	// A long daily series with every day moved is unusual but real.
	overrides := make([]EventOverride, 1500)
	if got, err := ExpandInRange(repeatingEvent(t, "20200101T080000Z", "FREQ=DAILY"), overrides, from, from.AddDate(0, 0, 7)); err != nil || len(got) != 7 {
		t.Errorf("a series with many changes: %d instances, %v", len(got), err)
	}
}

// One hostile event must not stop the rest of the calendar from arriving.
func TestCalDAVSyncSurvivesHostileRules(t *testing.T) {
	answer := `<?xml version="1.0" encoding="utf-8"?><D:multistatus xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav">`
	add := func(name, ics string) {
		answer += fmt.Sprintf(`<D:response><D:href>/cal/%s.ics</D:href><D:propstat><D:prop><D:getetag>"%s"</D:getetag><C:calendar-data>%s</C:calendar-data></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>`, name, name, ics)
	}
	add("good", sampleNonRecurringICS)
	n := 0
	for _, c := range hostileRules {
		n++
		add(fmt.Sprint("h", n), repeatingICS(fmt.Sprintf("hostile-%d", n), c[0], c[1]))
	}
	answer += `</D:multistatus>`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = w.Write([]byte(answer))
	}))
	defer server.Close()

	store := newTestStore(t)
	source := Source{ID: "s", Type: SourceTypeCalDAV, Name: "s", URL: server.URL, Username: "u", Enabled: true, Writable: true, CreatedAt: 1}
	calendar := Calendar{ID: "c", SourceID: "s", URL: "/cal/", DisplayName: "c", Visible: true, CreatedAt: 1}
	if err := store.WithTx(func(tx *sql.Tx) error {
		if err := store.CreateSourceTx(tx, source); err != nil {
			return err
		}
		return store.CreateCalendarTx(tx, calendar)
	}); err != nil {
		t.Fatal(err)
	}
	if err := (caldavProvider{store: store, secrets: fakeSecrets{password: "x"}}).SyncCalendar(context.Background(), source, calendar); err != nil {
		t.Fatal(err)
	}
	stored, err := store.ListEventETags("c")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := stored["non-recurring-1@example.com"]; !ok {
		t.Fatalf("the ordinary event is missing: %v", stored)
	}
}

// A computer that reads its calendar through a helper sees the ordinary events
// too, whatever else the calendar holds.
func TestRemoteEventsLeaveOutHostileRules(t *testing.T) {
	store := newTestStore(t)
	if err := store.WithTx(func(tx *sql.Tx) error {
		if err := store.CreateSourceTx(tx, Source{ID: "s", Type: SourceTypeLocal, Name: "s", Enabled: true, CreatedAt: 1}); err != nil {
			return err
		}
		if err := store.CreateCalendarTx(tx, Calendar{ID: "c", SourceID: "s", DisplayName: "c", Visible: true, CreatedAt: 1}); err != nil {
			return err
		}
		add := func(id, start, rule string) error {
			ev := repeatingEvent(t, start, rule)
			ev.ID, ev.UID, ev.CalendarID, ev.Summary = id, id, "c", id
			return store.UpsertEventTx(tx, ev)
		}
		if err := add("ordinary", "20260101T080000Z", "FREQ=DAILY"); err != nil {
			return err
		}
		for name, c := range hostileRules {
			if err := add(name, c[0], c[1]); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	got, err := store.RemoteEventsInRange(context.Background(), []string{"c"}, from.Unix(), from.AddDate(0, 0, 7).Unix())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 7 {
		t.Fatalf("%d instances, want the 7 ordinary ones", len(got))
	}
}
