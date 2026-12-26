package app

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/mail"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// memoryGmail is a Gmail account in memory: mail with labels, a log of changes,
// drafts, and mail in the trash or spam hidden from the other labels. It answers
// only what the service may ask; anything else fails the test.
type memoryGmail struct {
	t      *testing.T
	mu     sync.Mutex
	mail   []*gmailMail // oldest first
	drafts map[string]string
	log    []gmailChange
	next   int
}

type gmailMail struct {
	id, thread string
	raw        []byte
	labels     []string
	received   time.Time
	history    int
}

type gmailChange struct {
	history            int
	kind, mail, thread string // kind as in Gmail's log
}

// gmailUserLabels are the labels a person has made, by id.
var gmailUserLabels = map[string]string{"Label_1": "Work"}

// gmailPlaces gives the label and the app's folder of a mailbox that is called
// something else on an IMAP server. Archived mail has no label.
var gmailPlaces = map[string][2]string{
	"INBOX": {"INBOX", "INBOX"}, "Work": {"Label_1", "Work"}, "Sent": {"SENT", "SENT"}, "Drafts": {"DRAFT", "DRAFT"},
	"Trash": {"TRASH", "TRASH"}, "Junk": {"SPAM", "SPAM"}, "Archive": {"", "[Gmail]/All Mail"},
}

// gmailAccounts are the accounts of the tests that run now, by access token.
var (
	gmailAccounts  sync.Map
	gmailTransport sync.Once
)

type gmailRoundTripper struct{ others http.RoundTripper }

func (g gmailRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "gmail.googleapis.com" {
		return g.others.RoundTrip(r)
	}
	account, ok := gmailAccounts.Load(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if !ok {
		return &http.Response{StatusCode: http.StatusUnauthorized, Header: http.Header{}, Body: http.NoBody, Request: r}, nil
	}
	status, answer := account.(*memoryGmail).answer(r)
	body, err := json.Marshal(answer)
	if err != nil {
		return nil, err
	}
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(bytes.NewReader(body)), Request: r}, nil
}

func newMemoryGmail(t *testing.T) *memoryGmail {
	t.Helper()
	// The service's Gmail client uses the standard transport and Google's address.
	gmailTransport.Do(func() { http.DefaultTransport = gmailRoundTripper{http.DefaultTransport} })
	g := &memoryGmail{t: t, drafts: map[string]string{}, next: 100}
	gmailAccounts.Store(t.Name(), g)
	t.Cleanup(func() { gmailAccounts.Delete(t.Name()) })
	return g
}

func (g *memoryGmail) changed(kind string, m *gmailMail) {
	g.next++
	m.history = g.next
	g.log = append(g.log, gmailChange{g.next, kind, m.id, m.thread})
}

// add stores a mail, in the conversation of the mail that it answers.
func (g *memoryGmail) add(raw []byte, thread string, labels ...string) *gmailMail {
	g.next++
	id := "g" + strconv.Itoa(g.next)
	if thread == "" {
		thread = id
	}
	m := &gmailMail{id: id, thread: thread, raw: raw, labels: slices.Clone(labels), received: time.Now()}
	if n := len(g.mail); n > 0 && !m.received.After(g.mail[n-1].received.Add(time.Millisecond)) {
		m.received = g.mail[n-1].received.Add(time.Millisecond) // Gmail tells the time in milliseconds
	}
	g.mail = append(g.mail, m)
	g.changed("messagesAdded", m)
	return m
}

func (g *memoryGmail) find(id string) *gmailMail {
	for _, m := range g.mail {
		if m.id == id {
			return m
		}
	}
	return nil
}

func (g *memoryGmail) remove(m *gmailMail) {
	g.mail = slices.DeleteFunc(g.mail, func(other *gmailMail) bool { return other == m })
	g.changed("messagesDeleted", m)
}

func (m *gmailMail) has(label string) bool { return slices.Contains(m.labels, label) }
func (m *gmailMail) binned() bool          { return m.has("TRASH") || m.has("SPAM") }

func (m *gmailMail) header(name string) string {
	parsed, err := mail.ReadMessage(bytes.NewReader(m.raw))
	if err != nil {
		return ""
	}
	return parsed.Header.Get(name)
}

func (g *memoryGmail) relabel(m *gmailMail, add, remove []string) {
	for _, label := range add {
		if !m.has(label) {
			m.labels = append(m.labels, label)
		}
	}
	m.labels = slices.DeleteFunc(m.labels, func(label string) bool { return slices.Contains(remove, label) })
	g.changed("labelsAdded", m)
}

// listed are the mails of a request, newest first, as Gmail lists them.
func (g *memoryGmail) listed(q url.Values) []*gmailMail {
	found := []*gmailMail{}
	bins := q.Get("includeSpamTrash") == "true" || strings.Contains(q.Get("q"), "in:anywhere")
	for _, m := range slices.Backward(g.mail) {
		wanted := bins || !m.binned()
		for _, label := range q["labelIds"] {
			wanted = wanted && m.has(label)
		}
		// Parentheses around words that must all match change nothing.
		for _, word := range strings.Fields(strings.NewReplacer("(", " ", ")", " ").Replace(q.Get("q"))) {
			switch key, value, _ := strings.Cut(word, ":"); key {
			case "in": // anywhere, above
			case "-in":
				wanted = wanted && !m.has(strings.ToUpper(value))
			case "label":
				wanted = wanted && slices.ContainsFunc(m.labels, func(l string) bool {
					return strings.EqualFold(l, value) || strings.EqualFold(gmailUserLabels[l], value)
				})
			case "is":
				wanted = wanted && m.has(strings.ToUpper(value))
			case "after":
				seconds, err := strconv.ParseInt(value, 10, 64)
				wanted = wanted && err == nil && m.received.Unix() > seconds
			case "rfc822msgid":
				wanted = wanted && strings.Trim(m.header("Message-ID"), "<>") == strings.Trim(value, `<>"`)
			default:
				if value != "" || strings.HasPrefix(word, "-") {
					g.t.Errorf("Gmail was asked to search %q", q.Get("q"))
				}
				wanted = wanted && strings.Contains(string(m.raw), word)
			}
		}
		if wanted {
			found = append(found, m)
		}
	}
	return found
}

// part is a mail or a part of it, as Gmail takes it apart.
func gmailPart(id string, header map[string][]string, body io.Reader) map[string]any {
	headers := []map[string]string{}
	for name, values := range header {
		for _, value := range values {
			headers = append(headers, map[string]string{"name": name, "value": value})
		}
	}
	get := func(name string) string { return http.Header(header).Get(name) }
	kind, params, err := mime.ParseMediaType(get("Content-Type"))
	if err != nil {
		kind = "text/plain"
	}
	_, disposition, _ := mime.ParseMediaType(get("Content-Disposition"))
	part := map[string]any{"partId": id, "mimeType": kind, "filename": disposition["filename"], "headers": headers}
	if strings.HasPrefix(kind, "multipart/") {
		parts := []any{}
		for reader := multipart.NewReader(body, params["boundary"]); ; {
			child, err := reader.NextPart()
			if err != nil {
				break
			}
			parts = append(parts, gmailPart(strings.TrimPrefix(id+"."+strconv.Itoa(len(parts)), "."), child.Header, child))
		}
		part["parts"] = parts
		return part
	}
	data, _ := io.ReadAll(body)
	content := map[string]any{"size": len(data)}
	if disposition["filename"] != "" {
		content["attachmentId"] = "part-" + id
	} else {
		content["data"] = base64.RawURLEncoding.EncodeToString(data)
	}
	part["body"] = content
	return part
}

func (m *gmailMail) wire(format string) map[string]any {
	answer := map[string]any{"id": m.id, "threadId": m.thread, "labelIds": m.labels, "historyId": strconv.Itoa(m.history),
		"internalDate": strconv.FormatInt(m.received.UnixMilli(), 10), "sizeEstimate": len(m.raw)}
	if format == "raw" {
		answer["raw"] = base64.RawURLEncoding.EncodeToString(m.raw)
		return answer
	}
	parsed, err := mail.ReadMessage(bytes.NewReader(m.raw))
	if err != nil {
		return answer
	}
	payload := gmailPart("", parsed.Header, parsed.Body)
	if format == "metadata" {
		delete(payload, "parts")
		delete(payload, "body")
	}
	answer["payload"] = payload
	return answer
}

func (g *memoryGmail) answer(r *http.Request) (int, any) {
	g.mu.Lock()
	defer g.mu.Unlock()
	var body struct {
		IDs            []string `json:"ids"`
		AddLabelIDs    []string `json:"addLabelIds"`
		RemoveLabelIDs []string `json:"removeLabelIds"`
		LabelIDs       []string `json:"labelIds"`
		Raw            string   `json:"raw"`
		ThreadID       string   `json:"threadId"`
		Message        struct {
			Raw string `json:"raw"`
		} `json:"message"`
	}
	if r.Body != nil {
		if data, _ := io.ReadAll(r.Body); len(data) > 0 {
			if err := json.Unmarshal(data, &body); err != nil {
				g.t.Errorf("Gmail was sent %q: %v", data, err)
			}
		}
	}
	decode := func(text string) []byte {
		raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(text, "="))
		if err != nil {
			g.t.Errorf("Gmail was sent a mail that is not base64url: %v", err)
		}
		return raw
	}
	missing := map[string]any{"error": map[string]any{"code": 404, "message": "Requested entity was not found."}}
	q := r.URL.Query()
	path := strings.Split(strings.TrimPrefix(r.URL.Path, "/gmail/v1/users/me/"), "/")
	ask := r.Method + " " + path[0]
	id := ""
	if len(path) > 1 {
		id, ask = path[1], ask+"/"
	}
	if len(path) > 2 {
		ask += path[2]
	}
	found := g.find(id)
	switch ask {
	case "GET profile":
		return 200, map[string]any{"emailAddress": "me@example.test", "historyId": strconv.Itoa(g.next)}
	case "GET labels":
		labels := []any{}
		for _, id := range []string{"INBOX", "SENT", "DRAFT", "TRASH", "SPAM", "STARRED", "UNREAD", "IMPORTANT"} {
			labels = append(labels, map[string]string{"id": id, "name": id, "type": "system"})
		}
		for id, name := range gmailUserLabels {
			labels = append(labels, map[string]string{"id": id, "name": name, "type": "user", "labelListVisibility": "labelShow"})
		}
		return 200, map[string]any{"labels": labels}
	case "GET labels/":
		total, unread := 0, 0
		for _, m := range g.listed(url.Values{"labelIds": {id}, "includeSpamTrash": {strconv.FormatBool(id == "TRASH" || id == "SPAM")}}) {
			total++
			if m.has("UNREAD") {
				unread++
			}
		}
		return 200, map[string]any{"id": id, "messagesTotal": total, "messagesUnread": unread}
	case "GET history":
		start, _ := strconv.Atoi(q.Get("startHistoryId"))
		entries := []any{}
		for _, change := range g.log {
			if change.history > start {
				ref := map[string]string{"id": change.mail, "threadId": change.thread}
				entries = append(entries, map[string]any{"id": strconv.Itoa(change.history), "messages": []any{ref}, change.kind: []any{map[string]any{"message": ref}}})
			}
		}
		return 200, map[string]any{"history": entries, "historyId": strconv.Itoa(g.next)}
	case "GET messages", "GET threads":
		refs, seen := []any{}, map[string]bool{}
		for _, m := range g.listed(q) {
			if ask == "GET messages" {
				refs = append(refs, map[string]string{"id": m.id, "threadId": m.thread})
			} else if !seen[m.thread] {
				seen[m.thread] = true
				refs = append(refs, map[string]string{"id": m.thread})
			}
		}
		return 200, map[string]any{path[0]: refs, "resultSizeEstimate": len(refs)}
	case "GET threads/":
		messages := []any{}
		for _, m := range g.mail {
			if m.thread == id {
				messages = append(messages, m.wire(q.Get("format")))
			}
		}
		if len(messages) == 0 {
			return 404, missing
		}
		return 200, map[string]any{"id": id, "messages": messages}
	case "GET messages/":
		if found == nil {
			return 404, missing
		}
		return 200, found.wire(q.Get("format"))
	case "GET messages/attachments":
		if found == nil {
			return 404, missing
		}
		var data []byte
		var look func(part map[string]any)
		look = func(part map[string]any) {
			if content, ok := part["body"].(map[string]any); ok && content["attachmentId"] == path[3] {
				data = []byte("1;2")
			}
			children, _ := part["parts"].([]any)
			for _, child := range children {
				look(child.(map[string]any))
			}
		}
		look(found.wire("full")["payload"].(map[string]any))
		return 200, map[string]any{"size": len(data), "data": base64.RawURLEncoding.EncodeToString(data)}
	case "POST messages/modify":
		if found == nil {
			return 404, missing
		}
		g.relabel(found, body.AddLabelIDs, body.RemoveLabelIDs)
		return 200, found.wire("minimal")
	case "POST threads/modify":
		for _, m := range g.mail {
			if m.thread == id {
				g.relabel(m, body.AddLabelIDs, body.RemoveLabelIDs)
			}
		}
		return 200, map[string]any{"id": id}
	case "POST messages/":
		switch id {
		case "batchModify":
			for _, id := range body.IDs {
				if m := g.find(id); m != nil {
					g.relabel(m, body.AddLabelIDs, body.RemoveLabelIDs)
				}
			}
			return 204, nil
		case "batchDelete":
			for _, id := range body.IDs {
				if m := g.find(id); m != nil {
					g.remove(m)
				}
			}
			return 204, nil
		}
	case "DELETE messages/":
		if found == nil {
			return 404, missing
		}
		g.remove(found)
		return 204, nil
	case "POST messages":
		return 200, g.add(decode(body.Raw), body.ThreadID, body.LabelIDs...).wire("minimal")
	case "GET drafts":
		refs := []any{}
		for draft, message := range g.drafts {
			refs = append(refs, map[string]any{"id": draft, "message": map[string]string{"id": message}})
		}
		return 200, map[string]any{"drafts": refs}
	case "POST drafts", "PUT drafts/":
		if ask == "PUT drafts/" {
			if g.drafts[id] == "" {
				return 404, missing
			}
			g.remove(g.find(g.drafts[id]))
		} else {
			id = "r" + strconv.Itoa(g.next+1)
		}
		m := g.add(decode(body.Message.Raw), body.ThreadID, "DRAFT")
		g.drafts[id] = m.id
		return 200, map[string]any{"id": id, "message": m.wire("minimal")}
	case "GET drafts/":
		m := g.find(g.drafts[id])
		if m == nil {
			return 404, missing
		}
		return 200, map[string]any{"id": id, "message": m.wire(q.Get("format"))}
	case "DELETE drafts/":
		m := g.find(g.drafts[id])
		if m == nil {
			return 404, missing
		}
		g.remove(m)
		delete(g.drafts, id)
		return 204, nil
	case "GET settings/sendAs":
		return 200, map[string]any{"sendAs": []any{map[string]any{"sendAsEmail": "me@example.test", "isPrimary": true, "isDefault": true}}}
	}
	g.t.Errorf("Gmail was asked %s %s", r.Method, r.URL.Path)
	return 400, map[string]any{"error": map[string]any{"code": 400, "message": "not in this test"}}
}

// append puts a mail in a mailbox, unread, as it comes from a sender.
func (g *memoryGmail) append(box, raw string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	labels := []string{"UNREAD"}
	if label := gmailPlaces[box][0]; label != "" {
		labels = append(labels, label)
	}
	thread, incoming := "", &gmailMail{raw: []byte(raw)}
	for _, m := range g.mail {
		if answers := incoming.header("In-Reply-To"); answers != "" && answers == m.header("Message-ID") {
			thread = m.thread
		}
	}
	g.add([]byte(raw), thread, labels...)
}

// holds is what Gmail's own page shows in a mailbox, with * for unread and !
// for starred. In Archive it is the mail that is nowhere else.
func (g *memoryGmail) holds(box string) []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	label := gmailPlaces[box][0]
	found := []string{}
	for _, m := range g.mail {
		if label == "" && slices.ContainsFunc(m.labels, func(l string) bool { return l != "UNREAD" && l != "STARRED" }) ||
			label != "" && (!m.has(label) || m.binned() && label != "TRASH" && label != "SPAM") {
			continue
		}
		subject := m.header("Subject")
		if m.has("UNREAD") {
			subject += "*"
		}
		if m.has("STARRED") {
			subject += "!"
		}
		found = append(found, subject)
	}
	slices.Sort(found)
	return found
}

func (g *memoryGmail) path(box string) string { return gmailPlaces[box][1] }

// label adds and takes off labels as Gmail's own page does; empty is none.
func (g *memoryGmail) label(subject, add, remove string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, m := range g.mail {
		if m.header("Subject") == subject {
			g.relabel(m, slices.DeleteFunc([]string{add}, func(l string) bool { return l == "" }), []string{remove})
			return
		}
	}
	g.t.Fatalf("no %q in Gmail", subject)
}

func (g *memoryGmail) reads(_, subject string) { g.label(subject, "", "UNREAD") }

func (g *memoryGmail) moves(box, subject, to string) {
	if to != "" {
		g.label(subject, gmailPlaces[to][0], gmailPlaces[box][0])
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, m := range g.mail {
		if m.header("Subject") == subject {
			g.remove(m)
			return
		}
	}
}
