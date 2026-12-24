package sync

import (
	"errors"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/email"
)

// BodyReader takes mail apart somewhere else than in this process; see
// package mailreader. The HTML it returns is clean.
type BodyReader interface {
	ReadBody(raw []byte, messageID string) (*ParsedBody, error)
	CleanHTML(html string) (string, error)
}

// ErrBodyReaderUnavailable means that the reader could not be started. Any
// other error from a BodyReader means that this mail could not be read.
var ErrBodyReaderUnavailable = errors.New("mail reader is unavailable")

// SetBodyReader makes the engine read downloaded mail with reader. Set it
// before the first sync. A reader does not verify signatures, so an engine
// with signature verifiers keeps reading mail itself.
func (e *Engine) SetBodyReader(reader BodyReader) { e.bodyReader = reader }

// cleanHere cleans HTML in this process.
func (e *Engine) cleanHere(html string) string {
	if html == "" || e.sanitizer == nil {
		return html
	}
	return e.sanitizer.Sanitize(html)
}

// CleanHTML cleans HTML, with the reader if there is one. The result is empty
// if the reader failed on it; it is never uncleaned HTML.
func (e *Engine) CleanHTML(html string) string {
	if html == "" || e.bodyReader == nil {
		return e.cleanHere(html)
	}
	clean, err := e.bodyReader.CleanHTML(html)
	switch {
	case err == nil:
		return clean
	case errors.Is(err, ErrBodyReaderUnavailable):
		e.log.Warn().Err(err).Msg("Cleaning a mail in this process instead")
		return e.cleanHere(html)
	default:
		e.log.Warn().Err(err).Int("htmlLen", len(html)).Msg("Could not clean a mail; keeping its text only")
		return ""
	}
}

// readBody takes a downloaded mail apart. The HTML in the result is clean. It
// never fails: a caller that finds no body may take the mail for deleted.
func (e *Engine) readBody(raw []byte, messageID string, timeout time.Duration) *ParsedBody {
	if e.bodyReader != nil && e.smimeVerifier == nil && e.pgpVerifier == nil {
		parsed, err := e.bodyReader.ReadBody(raw, messageID)
		if err == nil {
			return parsed
		}
		if !errors.Is(err, ErrBodyReaderUnavailable) {
			e.log.Warn().Err(err).Int("rawLen", len(raw)).Msg("Could not read a mail; keeping its plain text")
			return &ParsedBody{BodyText: e.extractPlainTextFallback(raw)}
		}
		e.log.Warn().Err(err).Msg("Reading a mail in this process instead")
	}
	parsed := e.parseMessageBodyFull(raw, messageID, timeout)
	parsed.BodyHTML = e.cleanHere(parsed.BodyHTML)
	return parsed
}

// cleanBody cleans a body that arrived already taken apart.
func (e *Engine) cleanBody(parsed *ParsedBody) {
	html := parsed.BodyHTML
	parsed.BodyHTML = e.CleanHTML(html)
	if html != "" && parsed.BodyHTML == "" && parsed.BodyText == "" {
		parsed.BodyText = email.ExtractPlainTextFromHTML(html)
	}
}
