// Package unsubscribe leaves a mailing list the way its mail says: with one
// click (RFC 8058), by mail, or on a web page (RFC 2369).
//
// The headers come from whoever sent the mail, so nothing here trusts them:
// a request goes only to a public https address, follows no redirect and
// carries nothing but the fixed answer.
//
// The order of the ways and the guarded request are ideas from Petrel
// (https://github.com/Unfield/petrel); see docs/CREDITS.md.
package unsubscribe

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/mail"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/linkresolve"
)

// Kind is how a list can be left. Empty means the mail does not say.
type Kind string

const (
	OneClick Kind = "oneClick"
	Mail     Kind = "mail"
	Page     Kind = "page"
)

const oneClickBody = "List-Unsubscribe=One-Click"

// Way is the best way to leave the list a mail came from.
type Way struct {
	Kind    Kind   `json:"kind"`
	URL     string `json:"url,omitempty"`
	Address string `json:"address,omitempty"`
	Subject string `json:"subject,omitempty"`
	Body    string `json:"body,omitempty"`
}

// Parse picks the best way from List-Unsubscribe and List-Unsubscribe-Post:
// one click, then mail, then a page the user has to finish in the browser.
func Parse(list, post string) Way {
	var page, byMail Way
	for rest := list; ; {
		_, after, found := strings.Cut(rest, "<")
		if !found {
			break
		}
		address, after, found := strings.Cut(after, ">")
		if !found {
			break
		}
		rest = after
		u, err := url.Parse(strings.Join(strings.Fields(address), ""))
		if err != nil {
			continue
		}
		switch u.Scheme {
		case "https", "http":
			// Prefer https, whichever came first.
			if u.Hostname() != "" && u.User == nil && (page.Kind == "" || (u.Scheme == "https" && strings.HasPrefix(page.URL, "http:"))) {
				page = Way{Kind: Page, URL: u.String()}
			}
		case "mailto":
			if byMail.Kind == "" {
				byMail = parseMail(u)
			}
		}
	}
	agreed := strings.EqualFold(strings.Join(strings.Fields(post), ""), oneClickBody)
	if agreed && strings.HasPrefix(page.URL, "https:") {
		return Way{Kind: OneClick, URL: page.URL}
	}
	if byMail.Kind != "" {
		return byMail
	}
	return page
}

func parseMail(u *url.URL) Way {
	to, err := url.PathUnescape(u.Opaque)
	if err != nil {
		return Way{}
	}
	// One recipient only; any others, cc and bcc in the address are ignored.
	address, err := mail.ParseAddress(to)
	if err != nil {
		return Way{}
	}
	// A quoted name has lost its quotes here: `"a@x, b"@y` would read as two
	// recipients. No list uses one.
	if (&mail.Address{Address: address.Address}).String() != "<"+address.Address+">" {
		return Way{}
	}
	q := u.Query()
	way := Way{Kind: Mail, Address: address.Address, Subject: strings.Join(strings.Fields(q.Get("subject")), " "), Body: q.Get("body")}
	if way.Subject == "" {
		way.Subject = "unsubscribe"
	}
	return way
}

// Poster sends one-click requests. The zero value is ready to use.
type Poster struct {
	allowPrivate bool        // tests only
	tls          *tls.Config // tests only
}

// Post asks the list to remove the reader. Anything but a 2xx answer is an error.
func (p Poster) Post(ctx context.Context, rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return errors.New("one-click unsubscribing needs an https address")
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		// Checked on the address actually dialled, so a name cannot change
		// its answer in between.
		to, err := netip.ParseAddrPort(address)
		if err != nil {
			return err
		}
		if !p.allowPrivate && linkresolve.IsBlockedIP(to.Addr()) {
			return fmt.Errorf("refusing non-public address %s", to.Addr())
		}
		return nil
	}}
	transport := &http.Transport{DialContext: dialer.DialContext, TLSClientConfig: p.tls, TLSHandshakeTimeout: 10 * time.Second, DisableKeepAlives: true}
	client := &http.Client{Transport: transport, Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), strings.NewReader(oneClickBody))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("the list answered %s", resp.Status)
	}
	return nil
}
