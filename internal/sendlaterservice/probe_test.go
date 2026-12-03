package sendlaterservice

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
)

type fakeLister struct {
	calls atomic.Int32
	err   error
}

func (f *fakeLister) ListScheduledSends(context.Context) ([]v1.ScheduledSendStatus, error) {
	f.calls.Add(1)
	return nil, f.err
}

func apiError(status int, code v1.ErrorCode) error {
	return &client.APIError{StatusCode: status, Fault: v1.NewFault(code, "x", false, nil)}
}

func TestProbeSupportedWhenListSucceedsAndIsCached(t *testing.T) {
	var probe Probe
	lister := &fakeLister{}
	for i := 0; i < 3; i++ {
		if !probe.Supported(context.Background(), "https://helper", lister) {
			t.Fatal("list succeeded but Supported is false")
		}
	}
	if lister.calls.Load() != 1 {
		t.Fatalf("probe called %d times, want 1 (cached)", lister.calls.Load())
	}
}

func TestProbeUnsupportedOn403And404AndCachesIt(t *testing.T) {
	for name, err := range map[string]error{
		"403 capability denied": apiError(http.StatusForbidden, v1.CodeCapabilityDenied),
		"404 api error":         apiError(http.StatusNotFound, v1.CodeNotFound),
		"404 plain":             &client.HTTPError{StatusCode: http.StatusNotFound, Body: "404 page not found"},
	} {
		t.Run(name, func(t *testing.T) {
			var probe Probe
			lister := &fakeLister{err: err}
			for i := 0; i < 2; i++ {
				if probe.Supported(context.Background(), "k", lister) {
					t.Fatal("Supported is true")
				}
			}
			if lister.calls.Load() != 1 {
				t.Fatalf("calls = %d, want 1 (cached)", lister.calls.Load())
			}
		})
	}
}

func TestProbeDoesNotCacheOtherErrors(t *testing.T) {
	var probe Probe
	lister := &fakeLister{err: errors.New("connection refused")}
	if probe.Supported(context.Background(), "k", lister) {
		t.Fatal("transient error reported as supported")
	}
	lister.err = nil
	if !probe.Supported(context.Background(), "k", lister) {
		t.Fatal("recovered helper still unsupported: the error was cached")
	}
	if lister.calls.Load() != 2 {
		t.Fatalf("calls = %d, want 2", lister.calls.Load())
	}
	lister.err = apiError(http.StatusInternalServerError, v1.CodeInternal)
	probe.Reset()
	if probe.Supported(context.Background(), "k", lister) {
		t.Fatal("500 reported as supported")
	}
	lister.err = nil
	if !probe.Supported(context.Background(), "k", lister) {
		t.Fatal("500 was cached")
	}
}

func TestProbeCachesPerConnectionKeyAndResets(t *testing.T) {
	var probe Probe
	old := &fakeLister{err: apiError(http.StatusNotFound, v1.CodeNotFound)}
	if probe.Supported(context.Background(), "old-helper", old) {
		t.Fatal("old helper supported")
	}
	fresh := &fakeLister{}
	if !probe.Supported(context.Background(), "new-helper", fresh) {
		t.Fatal("a different connection reused the cached false")
	}
	probe.Reset()
	if !probe.Supported(context.Background(), "old-helper", fresh) {
		t.Fatal("Reset did not clear the cache")
	}
}
