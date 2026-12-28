package app

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	"rsc.io/qr"
)

// Why no phone can be added. The settings page has a text for each.
const (
	phoneProblemLocal          = "local"           // mail comes from this computer, which a phone cannot reach
	phoneProblemOwnCertificate = "own_certificate" // the phone would not trust the helper's certificate
	phoneProblemNotAllowed     = "not_allowed"     // this computer's grant is too small
	phoneProblemOldHelper      = "old_helper"      // the helper does not know phones yet
	phoneProblemUnreachable    = "unreachable"
)

// PhoneAccess lists the phones that can schedule mail through the helper.
type PhoneAccess struct {
	Problem string        `json:"problem"`
	Phones  []PhoneClient `json:"phones"`
}

// PhoneClient is one phone.
type PhoneClient struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
}

// PhoneLink is what a phone opens to get access: a link and the same link as a
// QR code, one string per row with 1 for a dark square.
type PhoneLink struct {
	Link      string   `json:"link"`
	QR        []string `json:"qr"`
	Host      string   `json:"host"`
	ExpiresAt string   `json:"expiresAt"`
}

// phoneClient returns the client and address of a helper that phones can reach.
func (a *App) phoneClient() (*automationclient.Client, *url.URL, string) {
	if a.mailboxService == nil || a.GetMailboxServiceEndpoint() == mailboxServiceEndpoint {
		return nil, nil, phoneProblemLocal
	}
	client, err := a.mailboxService.getClient()
	if err != nil {
		return nil, nil, phoneProblemUnreachable
	}
	endpoint, err := url.Parse(a.GetMailboxServiceEndpoint())
	if err != nil {
		return nil, nil, phoneProblemUnreachable
	}
	a.mailboxService.mu.Lock()
	pinned := a.mailboxService.credential != nil && a.mailboxService.credential.CertSHA256 != ""
	a.mailboxService.mu.Unlock()
	if host := endpoint.Hostname(); host == "localhost" || strings.HasPrefix(host, "127.") || host == "::1" {
		return nil, nil, phoneProblemLocal
	}
	if pinned {
		return nil, nil, phoneProblemOwnCertificate
	}
	return client, endpoint, ""
}

func phoneProblem(err error) string {
	status := 0
	var apiErr *automationclient.APIError
	var httpErr *automationclient.HTTPError
	if errors.As(err, &apiErr) {
		status = apiErr.StatusCode
	} else if errors.As(err, &httpErr) {
		status = httpErr.StatusCode
	}
	switch status {
	case http.StatusForbidden:
		return phoneProblemNotAllowed
	case http.StatusNotFound:
		return phoneProblemOldHelper
	}
	return phoneProblemUnreachable
}

// GetPhones lists the phones, or tells why there can be none.
func (a *App) GetPhones() PhoneAccess {
	client, _, problem := a.phoneClient()
	if problem != "" {
		return PhoneAccess{Problem: problem, Phones: []PhoneClient{}}
	}
	ctx, cancel := context.WithTimeout(a.helperCommandContext(), mailboxRemoteAPIRequestTimeout)
	defer cancel()
	phones, err := client.ListPhones(ctx)
	if err != nil {
		return PhoneAccess{Problem: phoneProblem(err), Phones: []PhoneClient{}}
	}
	access := PhoneAccess{Phones: make([]PhoneClient, 0, len(phones))}
	for _, phone := range phones {
		access.Phones = append(access.Phones, PhoneClient{ID: phone.ID, Name: phone.Name, CreatedAt: phone.CreatedAt.Format(time.RFC3339)})
	}
	return access
}

// NewPhoneLink makes a link that gives one phone access to Send Later. The
// link works once, for 15 minutes, and ends the link made before it.
func (a *App) NewPhoneLink() (PhoneLink, error) {
	client, endpoint, problem := a.phoneClient()
	if problem != "" {
		return PhoneLink{}, errors.New(problem)
	}
	ctx, cancel := context.WithTimeout(a.helperCommandContext(), mailboxRemoteAPIRequestTimeout)
	defer cancel()
	code, err := client.NewPhoneCode(ctx)
	if err != nil {
		return PhoneLink{}, errors.New(phoneProblem(err))
	}
	link := "openmailbox://pair?" + url.Values{"helper": {endpoint.Scheme + "://" + endpoint.Host}, "code": {code.Code}}.Encode()
	picture, err := qr.Encode(link, qr.M)
	if err != nil {
		return PhoneLink{}, err
	}
	rows := make([]string, picture.Size)
	for y := range rows {
		row := make([]byte, picture.Size)
		for x := range row {
			row[x] = '0'
			if picture.Black(x, y) {
				row[x] = '1'
			}
		}
		rows[y] = string(row)
	}
	return PhoneLink{Link: link, QR: rows, Host: endpoint.Hostname(), ExpiresAt: code.ExpiresAt.Format(time.RFC3339)}, nil
}

// RemovePhone ends a phone's access. Mail it has scheduled is still sent.
func (a *App) RemovePhone(id string) error {
	client, _, problem := a.phoneClient()
	if problem != "" {
		return errors.New(problem)
	}
	ctx, cancel := context.WithTimeout(a.helperCommandContext(), mailboxRemoteAPIRequestTimeout)
	defer cancel()
	return client.RemovePhone(ctx, id)
}
