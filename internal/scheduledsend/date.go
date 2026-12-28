package scheduledsend

import (
	"bytes"
	"net/mail"
	"time"
)

// sentAt returns a copy of raw whose Date header says when the message leaves,
// in the UTC offset the client wrote. The client sets Date when it schedules
// and cannot know the time of a later reschedule or a late delivery. Every
// other byte is kept. A message without a Date header is copied unchanged.
func sentAt(raw []byte, at time.Time) []byte {
	for start := 0; start < len(raw); {
		end := headerLineEnd(raw, start)
		if len(bytes.TrimRight(raw[start:end], "\r\n")) == 0 {
			break
		}
		for end < len(raw) && (raw[end] == ' ' || raw[end] == '\t') {
			end = headerLineEnd(raw, end)
		}
		name, value, _ := bytes.Cut(raw[start:end], []byte(":"))
		if !bytes.EqualFold(name, []byte("Date")) {
			start = end
			continue
		}
		location := time.UTC
		if written, err := mail.ParseDate(string(bytes.TrimSpace(value))); err == nil {
			_, offset := written.Zone()
			location = time.FixedZone("", offset)
		}
		eol := raw[start+len(bytes.TrimRight(raw[start:end], "\r\n")) : end]
		return bytes.Join([][]byte{raw[:start], []byte("Date: " + at.In(location).Format(time.RFC1123Z)), eol, raw[end:]}, nil)
	}
	return bytes.Clone(raw)
}

func headerLineEnd(raw []byte, start int) int {
	if newline := bytes.IndexByte(raw[start:], '\n'); newline >= 0 {
		return start + newline + 1
	}
	return len(raw)
}
