package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/pgp"
	"github.com/ollisulopuisto/postilaatikko/internal/smime"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"
	"github.com/rs/zerolog"
)

// Send from an alias with its own server on a Gmail account goes to that
// server, never the Gmail API (owner 2026-12-16).
func TestSendUsesTheIdentitysOwnServer(t *testing.T) {
	a, db := contactOAuthFixture(t)
	ops := &composeOps{accountStore: a.accountStore, credStore: a.credStore, contactStore: a.contactStore, oauth2Manager: a.oauth2Manager,
		smimeStore: smime.NewStore(db.DB, zerolog.Nop()), pgpStore: pgp.NewStore(db.DB, zerolog.Nop())}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	identity, err := a.accountStore.CreateIdentity("mail", &account.IdentityConfig{Email: "alias@example.net", Name: "Alias",
		SMTP: &account.IdentitySMTP{Host: "127.0.0.1", Port: port, Security: account.SecurityTLS, Username: "alias"}})
	if err != nil {
		t.Fatal(err)
	}
	old := http.DefaultTransport
	http.DefaultTransport = contactsRoundTrip(func(req *http.Request) (*http.Response, error) {
		t.Errorf("alias mail reached %s", req.URL.Host)
		return nil, errors.New("unexpected")
	})
	defer func() { http.DefaultTransport = old }()
	msg := smtp.ComposeMessage{From: smtp.Address{Address: "alias@example.net"}, To: []smtp.Address{{Address: "recipient@example.test"}}, Subject: "test", TextBody: "body"}

	if _, err := ops.sendMessage(context.Background(), "mail", msg, nil); err == nil || !strings.Contains(err.Error(), "password") {
		t.Fatalf("missing password: want a password error, got %v", err)
	}
	if err := a.credStore.SetIdentitySMTPPassword(identity.ID, "secret"); err != nil {
		t.Fatal(err)
	}
	if _, err := ops.sendMessage(context.Background(), "mail", msg, nil); err == nil || !strings.Contains(err.Error(), strconv.Itoa(port)) {
		t.Fatalf("want a connection error from the alias's server, got %v", err)
	}
}

// Without a helper too, the Sent copy of such mail is filed through Gmail's
// API: the synced Sent folder is named by its label, which IMAP does not know.
func TestSentCopyIsFiledThroughGmailsAPI(t *testing.T) {
	a, db := contactOAuthFixture(t)
	ops := &composeOps{accountStore: a.accountStore, credStore: a.credStore, oauth2Manager: a.oauth2Manager, folderStore: folder.NewStore(db)}
	acc, err := a.accountStore.Get("mail")
	if err != nil {
		t.Fatal(err)
	}
	posted := ""
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	http.DefaultTransport = contactsRoundTrip(func(req *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(req.Body)
		posted = req.Method + " " + req.URL.Path + " " + string(body)
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"id":"copy"}`))}, nil
	})
	if err := ops.saveToSentFolder(context.Background(), "mail", acc, []byte("Subject: test\r\n\r\nbody"), "thread-1"); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(posted, "POST /gmail/v1/users/me/messages ") || !strings.Contains(posted, `"labelIds":["SENT"]`) || !strings.Contains(posted, `"threadId":"thread-1"`) {
		t.Fatalf("posted %q", posted)
	}
}

// pendingSendTexts reads what the app says about sends, by language.
func pendingSendTexts(t *testing.T, kind string) map[string]map[string]string {
	t.Helper()
	all := map[string]map[string]string{}
	for _, language := range []string{"en", "fi"} {
		data, err := os.ReadFile("../frontend/src/lib/i18n/locales/" + language + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var texts struct {
			PendingSend map[string]json.RawMessage `json:"pendingSend"`
		}
		if err := json.Unmarshal(data, &texts); err != nil {
			t.Fatal(err)
		}
		var ofKind map[string]string
		if err := json.Unmarshal(texts.PendingSend[kind], &ofKind); err != nil {
			t.Fatal(err)
		}
		all[language] = ofKind
	}
	return all
}

// The main window shows these texts, so every one must exist in each language.
func TestSendWarningsHaveTextsInEveryLanguage(t *testing.T) {
	for language, texts := range pendingSendTexts(t, "warning") {
		for _, code := range []string{"sent_copy_failed", "sent_draft_cleanup_failed", "something new", "confirmed_sent", "not_in_sent"} {
			if key := strings.TrimPrefix(sendWarningText(code), "pendingSend.warning."); texts[key] == "" {
				t.Errorf("%s: no text for %s (%s)", language, code, key)
			}
		}
	}
	for language, texts := range pendingSendTexts(t, "error") {
		for _, key := range []string{sendErrorUncertain, sendErrorText("delivery_failed"), sendErrorText("delivery_not_accepted_retry_safe")} {
			if texts[strings.TrimPrefix(key, "pendingSend.error.")] == "" {
				t.Errorf("%s: no text for %s", language, key)
			}
		}
	}
}
