// Package sendlaterservice holds the desktop's decisions about routing Send
// later through a paired mailbox service. It has no UI or app dependencies so
// it can be tested without the desktop toolchain.
package sendlaterservice

import (
	"context"
	"errors"
	"net/http"
	"sync"

	"github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
)

// Lister is the one helper call the support probe needs.
type Lister interface {
	ListScheduledSends(ctx context.Context) ([]v1.ScheduledSendStatus, error)
}

// Probe remembers, per connection, whether the helper serves scheduled sends.
// Only definite answers are cached: success, 404 (older helper) and 403 (the
// grant lacks the schedule scopes). Timeouts and other failures are retried on
// the next call.
type Probe struct {
	mu    sync.Mutex
	known map[string]bool
	// denied marks connections whose grant lacks the schedule scopes.
	denied map[string]bool
}

// Denied reports whether the helper behind key serves scheduled sends but not
// to this device. Ask after Supported.
func (p *Probe) Denied(key string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.denied[key]
}

// Supported reports whether the helper behind key serves scheduled sends.
func (p *Probe) Supported(ctx context.Context, key string, api Lister) bool {
	p.mu.Lock()
	if value, ok := p.known[key]; ok {
		p.mu.Unlock()
		return value
	}
	p.mu.Unlock()
	_, err := api.ListScheduledSends(ctx)
	switch {
	case err == nil:
		p.store(key, true)
		return true
	case definitelyUnsupported(err):
		p.store(key, false)
		if statusOf(err) == http.StatusForbidden {
			p.mu.Lock()
			if p.denied == nil {
				p.denied = map[string]bool{}
			}
			p.denied[key] = true
			p.mu.Unlock()
		}
	}
	return false
}

// Reset forgets every cached answer, for example after the connection changes.
func (p *Probe) Reset() {
	p.mu.Lock()
	p.known, p.denied = nil, nil
	p.mu.Unlock()
}

func (p *Probe) store(key string, value bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.known == nil {
		p.known = map[string]bool{}
	}
	p.known[key] = value
}

func definitelyUnsupported(err error) bool {
	code := statusOf(err)
	return code == http.StatusNotFound || code == http.StatusForbidden
}

func statusOf(err error) int {
	var api *client.APIError
	if errors.As(err, &api) {
		return api.StatusCode
	}
	var plain *client.HTTPError
	if errors.As(err, &plain) {
		return plain.StatusCode
	}
	return 0
}
