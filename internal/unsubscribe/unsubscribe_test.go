package unsubscribe

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	const oneClick = "List-Unsubscribe=One-Click"
	for _, tc := range []struct {
		name, list, post string
		want             Way
	}{
		{"one click", "<mailto:leave@list.example?subject=stop>, <https://list.example/u/1>", oneClick, Way{Kind: OneClick, URL: "https://list.example/u/1"}},
		{"one click with spaces and other case", "<https://list.example/u/1>", " list-unsubscribe = one-click ", Way{Kind: OneClick, URL: "https://list.example/u/1"}},
		{"a comma inside the address", "<https://list.example/u?a=1,2>", oneClick, Way{Kind: OneClick, URL: "https://list.example/u?a=1,2"}},
		{"folded header", "<mailto:leave@list.example>,\r\n <https://list.example/u/1>", oneClick, Way{Kind: OneClick, URL: "https://list.example/u/1"}},
		{"never one click without https", "<http://list.example/u/1>", oneClick, Way{Kind: Page, URL: "http://list.example/u/1"}},
		{"mail before a page", "<https://list.example/u/1>, <mailto:leave@list.example?subject=stop%20it&body=now>", "", Way{Kind: Mail, Address: "leave@list.example", Subject: "stop it", Body: "now"}},
		{"mail without a subject", "<mailto:leave@list.example>", "", Way{Kind: Mail, Address: "leave@list.example", Subject: "unsubscribe"}},
		{"page", "<https://list.example/u/1>", "", Way{Kind: Page, URL: "https://list.example/u/1"}},
		{"more than one recipient", "<mailto:a@list.example,b@other.example>", "", Way{}},
		{"two recipients in one quoted name", `<mailto:%22a@list.example,b%22@other.example>`, "", Way{}},
		{"mail command in a quoted name", `<mailto:%22a%3E%20SIZE=1%22@list.example>`, "", Way{}},
		{"line break in the subject", "<mailto:a@list.example?subject=x%0D%0ABcc:%20b@other.example>", "", Way{Kind: Mail, Address: "a@list.example", Subject: "x Bcc: b@other.example"}},
		{"script", "<javascript:alert(1)>", oneClick, Way{}},
		{"login in the address", "<https://user:pass@list.example/>", oneClick, Way{}},
		{"no brackets", "https://list.example/u/1", oneClick, Way{}},
		{"nothing", "", "", Way{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Parse(tc.list, tc.post); got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestPostSendsOnlyTheOneClickAnswer(t *testing.T) {
	var method, body, contentType, cookie, agent string
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		method, body, contentType, cookie, agent = r.Method, string(b), r.Header.Get("Content-Type"), r.Header.Get("Cookie"), r.UserAgent()
	}))
	defer s.Close()
	p := Poster{allowPrivate: true, tls: s.Client().Transport.(*http.Transport).TLSClientConfig}
	if err := p.Post(context.Background(), s.URL+"/u/1"); err != nil {
		t.Fatal(err)
	}
	if method != "POST" || body != "List-Unsubscribe=One-Click" || contentType != "application/x-www-form-urlencoded" || cookie != "" {
		t.Fatalf("%s %q %q %q", method, body, contentType, cookie)
	}
	if strings.Contains(strings.ToLower(agent), "postilaatikko") {
		t.Fatalf("the list learns which app is used: %q", agent)
	}
}

func TestPostRefusesOwnNetworkRedirectsAndErrors(t *testing.T) {
	reached := false
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/away":
			http.Redirect(w, r, "/target", http.StatusTemporaryRedirect)
		case "/target":
			reached = true
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer s.Close()
	tls := s.Client().Transport.(*http.Transport).TLSClientConfig
	if err := (Poster{tls: tls}).Post(context.Background(), s.URL); err == nil || !strings.Contains(err.Error(), "non-public") {
		t.Fatalf("an address in the own network was contacted: %v", err)
	}
	open := Poster{allowPrivate: true, tls: tls}
	if err := open.Post(context.Background(), s.URL+"/away"); err == nil || reached {
		t.Fatalf("followed a redirect (%v), err %v", reached, err)
	}
	if err := open.Post(context.Background(), s.URL+"/missing"); err == nil {
		t.Fatal("an error answer was taken as done")
	}
	if err := open.Post(context.Background(), strings.Replace(s.URL, "https:", "http:", 1)); err == nil {
		t.Fatal("posted without https")
	}
}
