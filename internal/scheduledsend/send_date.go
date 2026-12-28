package scheduledsend

import (
	"bytes"
	"net/mail"
	"strings"
	"time"
)

// datedMessage returns a copy of raw whose Date is the time it is sent. The
// client wrote that header when the mail was scheduled, which can be days
// earlier. Only the outermost header changes, so signed or encrypted content
// and the Message-ID stay as prepared.
func datedMessage(raw []byte, repeat *Repeat, now time.Time) []byte {
	return replaceHeader(raw, "Date", now.In(sendZone(raw, repeat)).Format(time.RFC1123Z))
}

// sendZone is the sender's time zone: that of the repeat rule, or else the one
// the client wrote in the message.
func sendZone(raw []byte, repeat *Repeat) *time.Location {
	if repeat != nil {
		if location, err := time.LoadLocation(repeat.Zone); err == nil {
			return location
		}
	}
	if message, err := mail.ReadMessage(bytes.NewReader(raw)); err == nil {
		if written, err := message.Header.Date(); err == nil {
			return written.Location()
		}
	}
	return time.UTC
}

// replaceHeader returns a copy of raw with one name header, at the top, in
// place of any it had. Every other byte is kept.
func replaceHeader(raw []byte, name, value string) []byte {
	eol := "\r\n"
	if end := bytes.IndexByte(raw, '\n'); end == 0 || (end > 0 && raw[end-1] != '\r') {
		eol = "\n"
	}
	out := make([]byte, 0, len(raw)+len(name)+len(value)+4)
	out = append(out, name+": "+value+eol...)
	skipping := false
	for rest := raw; len(rest) > 0; {
		size := bytes.IndexByte(rest, '\n') + 1
		if size == 0 {
			size = len(rest)
		}
		line := rest[:size]
		if len(bytes.TrimRight(line, "\r\n")) == 0 {
			return append(out, rest...)
		}
		if line[0] != ' ' && line[0] != '\t' {
			field, _, found := bytes.Cut(line, []byte(":"))
			skipping = found && strings.EqualFold(strings.TrimSpace(string(field)), name)
		}
		if !skipping {
			out = append(out, line...)
		}
		rest = rest[size:]
	}
	return out
}
