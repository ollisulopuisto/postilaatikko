package sync

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/logging"
)

type fakeReader struct{ err error }

func (f fakeReader) ReadBody([]byte, string) (*ParsedBody, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &ParsedBody{BodyHTML: "from the reader"}, nil
}

func (f fakeReader) CleanHTML(string) (string, error) { return "from the reader", f.err }

func TestReadBodyNeverLosesAMail(t *testing.T) {
	raw := []byte("Content-Type: text/html\r\n\r\n<p>hei</p><script>x()</script>")
	unavailable := fmt.Errorf("start: %w", ErrBodyReaderUnavailable)
	for name, test := range map[string]struct {
		err        error
		html, text string
	}{
		"works":       {nil, "from the reader", ""},
		"unavailable": {unavailable, "<p>hei</p>", ""},
		"bad mail":    {errors.New("crashed"), "", "<p>hei</p><script>x()</script>"}, // shown as text
	} {
		engine := &Engine{log: logging.WithComponent("test"), sanitizer: NewEngine(nil, nil, nil, nil, nil).sanitizer}
		engine.SetBodyReader(fakeReader{test.err})
		got := engine.readBody(raw, "m", 5*time.Second)
		if got == nil || got.BodyHTML != test.html || got.BodyText != test.text {
			t.Errorf("%s: %+v", name, got)
		}
		gmail := &ParsedBody{BodyHTML: "<p>hei</p><script>x()</script>"}
		engine.cleanBody(gmail)
		if strings.Contains(gmail.BodyHTML, "script") || gmail.BodyHTML+gmail.BodyText == "" {
			t.Errorf("%s: Gmail body %+v", name, gmail)
		}
	}
}
