package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
)

// #647: with a helper on another computer the source was not available at all.
func TestMessageSourceComesFromTheHelper(t *testing.T) {
	raw := []byte("Subject: Retki\r\nX-Byte: \xe4\r\n\r\nMoi\r\n")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/messages/m1/source" || r.URL.Query().Get("accountId") != "acc" {
			t.Errorf("request %s %s", r.Method, r.URL)
		}
		_ = json.NewEncoder(w).Encode(v1.Response[v1.MessageSource]{Data: v1.MessageSource{RFC822: raw}})
	}))
	defer server.Close()
	a := &App{ctx: context.Background(), remoteServiceMode: true, mailboxService: remoteDraftConnector(server.URL)}
	got, err := a.GetMessageSourceForAccount("acc", "m1")
	if err != nil || got != string(raw) {
		t.Fatalf("source = %q %v", got, err)
	}
	if _, err := a.GetMessageSourceForAccount("", "m1"); err == nil {
		t.Fatal("without an account there is nothing to ask for")
	}
}

func TestSourceFileName(t *testing.T) {
	for subject, want := range map[string]string{
		"Re: Retki / lauantai?":  "Re Retki lauantai.eml",
		"  ../../etc/passwd ":    "etc passwd.eml",
		"":                       "message.eml",
		"rivi\r\nvaihto":         "rivi vaihto.eml",
		strings.Repeat("ä", 200): strings.Repeat("ä", 80) + ".eml",
	} {
		if got := sourceFileName(subject); got != want {
			t.Errorf("%q: %q, want %q", subject, got, want)
		}
	}
}
