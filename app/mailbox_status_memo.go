package app

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
)

// statusMemoAge is how long a remote helper's answer is reused when nothing
// says that it may have changed.
const statusMemoAge = time.Minute

var remoteStatusUnavailable = MailboxServiceStatus{ErrorCode: "remote_unavailable", Message: "The configured remote mailbox service is not reachable or did not authorize this device."}

// statusMemo remembers that a remote helper is connected and what it allows,
// so a command does not wait for one more round trip before its own. It only
// saves the question: the helper checks the token and the capability on every
// request, so an outdated answer cannot let anything through.
//
// One memo belongs to one client: a new endpoint or pairing makes both anew.
// It is forgotten when a request is refused or does not get through, when the
// event stream ends or opens (the helper may have been updated meanwhile), and
// after statusMemoAge. Failures are never remembered. A local helper has no
// memo: commands fall back to the local store when it is not running, and
// asking it costs no network.
type statusMemo struct {
	client *automationclient.Client

	mu     sync.Mutex
	status MailboxServiceStatus
	at     time.Time // zero: nothing remembered
	asking *statusQuestion
}

// statusQuestion is one request that several callers wait for.
type statusQuestion struct {
	done   chan struct{}
	status MailboxServiceStatus
}

func (m *statusMemo) get(ctx context.Context, ask func(context.Context) MailboxServiceStatus) MailboxServiceStatus {
	m.mu.Lock()
	if age := wallClock().Sub(m.at); !m.at.IsZero() && age >= 0 && age < statusMemoAge {
		defer m.mu.Unlock()
		return m.status
	}
	question := m.asking
	if question == nil {
		question = &statusQuestion{done: make(chan struct{})}
		m.asking = question
		// The first caller may give up; the others still wait for the answer.
		go m.answer(context.WithoutCancel(ctx), question, ask)
	}
	m.mu.Unlock()
	select {
	case <-question.done:
		return question.status
	case <-ctx.Done():
		return remoteStatusUnavailable
	}
}

func (m *statusMemo) answer(ctx context.Context, question *statusQuestion, ask func(context.Context) MailboxServiceStatus) {
	question.status = remoteStatusUnavailable
	defer func() {
		m.mu.Lock()
		if m.asking == question { // not forgotten while the answer was on its way
			m.asking = nil
			if question.status.Connected {
				m.status, m.at = question.status, wallClock()
			}
		}
		m.mu.Unlock()
		close(question.done)
	}()
	defer recoverPanic("app.mailbox-service", "status")
	question.status = ask(ctx)
}

func (m *statusMemo) forget() {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.at, m.asking = time.Time{}, nil
}

// wallClock leaves out the monotonic reading, which stands still while a
// laptop sleeps.
func wallClock() time.Time { return time.Now().Round(0) }

// watch forgets the memo when a request over this transport shows that the
// answer may no longer hold.
func (m *statusMemo) watch(base http.RoundTripper) http.RoundTripper {
	if m == nil {
		return base
	}
	if base == nil {
		base = http.DefaultTransport
	}
	return statusWatch{base: base, memo: m}
}

type statusWatch struct {
	base http.RoundTripper
	memo *statusMemo
}

func (t statusWatch) RoundTrip(req *http.Request) (*http.Response, error) {
	response, err := t.base.RoundTrip(req)
	if err != nil {
		// A request the app itself gave up says nothing about the helper.
		if !errors.Is(req.Context().Err(), context.Canceled) {
			t.memo.forget()
		}
		return response, err
	}
	switch response.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden,
		http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		t.memo.forget()
	case http.StatusOK:
		if req.URL.Path == "/v1/events" {
			t.memo.forget()
		}
	}
	return response, nil
}

// forgetStatus makes the next command ask the remote helper anew.
func (c *mailboxServiceConnector) forgetStatus() {
	c.mu.Lock()
	memo := c.statusMemo
	c.mu.Unlock()
	memo.forget()
}
