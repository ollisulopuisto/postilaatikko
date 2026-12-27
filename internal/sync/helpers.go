package sync

import (
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	imapPkg "github.com/ollisulopuisto/postilaatikko/internal/imap"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// applyFlagsToMessage sets boolean flag fields on a Message from IMAP flags
func applyFlagsToMessage(m *message.Message, flags []imap.Flag) {
	for _, flag := range flags {
		switch flag {
		case imap.FlagSeen:
			m.IsRead = true
		case imap.FlagFlagged:
			m.IsStarred = true
		case imap.FlagAnswered:
			m.IsAnswered = true
		case imap.FlagDraft:
			m.IsDraft = true
		case imap.FlagDeleted:
			m.IsDeleted = true
		case "$Forwarded", "\\Forwarded":
			m.IsForwarded = true
		}
	}
}

// applyEnvelopeToMessage sets envelope fields on a Message from an IMAP envelope
func applyEnvelopeToMessage(m *message.Message, envelope *imap.Envelope) {
	defer sanitizeMessageHeaders(m)
	if envelope == nil {
		return
	}
	m.Subject = decodeMIMEWord(envelope.Subject)
	m.MessageID = envelope.MessageID
	if len(envelope.InReplyTo) > 0 {
		m.InReplyTo = envelope.InReplyTo[0]
	}
	m.Date = envelope.Date.UTC()

	// From
	if len(envelope.From) > 0 {
		m.FromName = decodeMIMEWord(envelope.From[0].Name)
		m.FromEmail = envelope.From[0].Addr()
	}

	// To
	if len(envelope.To) > 0 {
		m.ToList = addressListToJSON(envelope.To)
	}

	// Cc
	if len(envelope.Cc) > 0 {
		m.CcList = addressListToJSON(envelope.Cc)
	}

	// Reply-To
	if len(envelope.ReplyTo) > 0 {
		m.ReplyTo = envelope.ReplyTo[0].Addr()
	}
}

// addressListToJSON converts an address list to JSON
func addressListToJSON(addrs []imap.Address) string {
	type addr struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	}

	list := make([]addr, len(addrs))
	for i, a := range addrs {
		list[i] = addr{
			Name:  sanitizeHeader(decodeMIMEWord(a.Name)),
			Email: sanitizeHeader(a.Addr()),
		}
	}

	data, _ := json.Marshal(list)
	return sanitizeAddressJSON(string(data))
}

// textIsMarkup matches a plain-text body that is really HTML: it starts with a
// comment, a doctype, or a tag that only a page has there. A tag that people
// also write about needs an attribute.
var textIsMarkup = regexp.MustCompile(`(?i)^\s*<(?:!--|!doctype\s|(?:html|head|body|style|table|div)[\s>]|(?:link|meta|p|span|a|img|center|font)\s+[a-z-]+\s*=)`)

// mailSnippet is the preview of a mail from its two bodies. Some newsletters
// put HTML in the plain-text part; the list must not show its code.
func mailSnippet(text, htmlBody string) string {
	if textIsMarkup.MatchString(text) {
		text = stripHTMLTags(text)
	}
	if snippet := generateSnippet(text, 200); snippet != "" {
		return snippet
	}
	return generateSnippet(stripHTMLTags(htmlBody), 200)
}

// generateSnippet creates a preview snippet from message body.
// Optimization: single-pass scan into a strings.Builder that trims whitespace
// inline, skips quoted (">"-prefixed) lines, and stops early once maxLen
// characters are collected — avoiding the full-line strings.Split slice,
// per-line TrimSpace allocations, and a trailing strings.Join over the whole
// body. Since the result is truncated at maxLen anyway, processing stops as
// soon as enough characters are gathered instead of scanning the entire body.
func generateSnippet(body string, maxLen int) string {
	var sb strings.Builder
	sb.Grow(min(maxLen+16, len(body)))
	needSpace := false
	start := 0
	for start <= len(body) {
		// Find end of current line (up to '\n' or end of string).
		end := start
		for end < len(body) && body[end] != '\n' {
			end++
		}
		line := body[start:end]

		// Trim leading and trailing ASCII whitespace inline.
		ls := 0
		for ls < len(line) && (line[ls] == ' ' || line[ls] == '\t' || line[ls] == '\r') {
			ls++
		}
		le := len(line)
		for le > ls && (line[le-1] == ' ' || line[le-1] == '\t' || line[le-1] == '\r') {
			le--
		}
		trimmed := line[ls:le]

		if len(trimmed) > 0 && trimmed[0] != '>' { // Skip blank and quoted lines
			if needSpace {
				sb.WriteByte(' ')
			}
			sb.WriteString(trimmed)
			needSpace = true
			if sb.Len() >= maxLen {
				break // Enough for the truncated preview; no need to scan further.
			}
		}

		if end >= len(body) {
			break
		}
		start = end + 1 // Skip the '\n' and continue to the next line.
	}

	text := sb.String()
	if len(text) > maxLen {
		text = text[:maxLen] + "..."
	}
	return text
}

// equalFoldTagName compares a slice s[nameStart:nameEnd] against lowercase target.
// It uses an in-place ASCII fast path without heap allocations, and falls back to
// strings.EqualFold for non-ASCII runes (e.g. Unicode long-s U+017F folding to 's').
func equalFoldTagName(s string, nameStart, nameEnd int, target string) bool {
	slice := s[nameStart:nameEnd]
	if len(slice) == len(target) {
		match := true
		for i := 0; i < len(target); i++ {
			c := slice[i]
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			if c != target[i] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	// Fall back to strings.EqualFold if the slice contains non-ASCII bytes
	for i := 0; i < len(slice); i++ {
		if slice[i] >= 0x80 {
			return strings.EqualFold(slice, target)
		}
	}
	return false
}

// stripHTMLTags removes HTML tags (and the contents of <script>, <style> and
// <noscript> elements) and decodes HTML entities so the result is safe to use
// as a plain-text message preview snippet.
// Optimization: zero-allocation tag inspection scans index bounds directly
// and matches block tags with in-place ASCII case folding, avoiding substring
// and strings.ToLower allocations per tag.
func stripHTMLTags(s string) string {
	var result strings.Builder
	// Reserve the full input length as an upper bound so the builder grows at
	// most once. Email bodies are text-rich, so output is typically close to
	// the input size and this avoids repeated buffer reallocations.
	result.Grow(len(s))
	skipBlock := "" // "script"/"style"/"noscript": skip until its close tag

	i := 0
	for i < len(s) {
		if skipBlock != "" {
			if i+1 < len(s) && s[i] == '<' {
				nameStart, nameEnd, end := readTagIndices(s, i+1)
				if nameEnd > nameStart && s[nameStart] == '/' && equalFoldTagName(s, nameStart+1, nameEnd, skipBlock) {
					skipBlock = ""
					i = end
					continue
				}
			}
			i++
			continue
		}
		if s[i] == '<' {
			nameStart, nameEnd, end := readTagIndices(s, i+1)
			if nameEnd > nameStart && s[nameStart] == '/' {
				// Closing tag: only ends a skipped block.
				if skipBlock != "" && equalFoldTagName(s, nameStart+1, nameEnd, skipBlock) {
					skipBlock = ""
				}
			} else {
				switch {
				case equalFoldTagName(s, nameStart, nameEnd, "script"):
					skipBlock = "script"
				case equalFoldTagName(s, nameStart, nameEnd, "style"):
					skipBlock = "style"
				case equalFoldTagName(s, nameStart, nameEnd, "noscript"):
					skipBlock = "noscript"
				}
			}
			// Void tags and normal elements are fully consumed by readTagIndices,
			// so nothing is written for them.
			i = end
			continue
		}
		// Write a run of literal text in one shot instead of WriteRune per
		// byte. Text between tags dominates email bodies, so batching avoids
		// per-byte rune conversion and builder calls for every character.
		start := i
		for i < len(s) && s[i] != '<' {
			i++
		}
		result.WriteString(s[start:i])
	}
	return html.UnescapeString(result.String())
}

// readTagIndices reads an HTML tag starting at s[start] (the character after '<').
// It returns tag name slice indices [nameStart, nameEnd) and the index of the
// first character after the closing '>', or len(s) when the tag is not terminated.
// Quoted attribute values are respected so a '>' inside an attribute does not
// terminate the tag early.
func readTagIndices(s string, start int) (int, int, int) {
	i := start
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
		i++
	}
	nameStart := i
	for i < len(s) {
		c := s[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '>' || c == '=' {
			break
		}
		i++
	}
	nameEnd := i

	inQuote := byte(0)
	for i < len(s) {
		c := s[i]
		if inQuote != 0 {
			if c == inQuote {
				inQuote = 0
			}
			i++
			continue
		}
		if c == '"' || c == '\'' {
			inQuote = c
			i++
			continue
		}
		if c == '>' {
			return nameStart, nameEnd, i + 1
		}
		i++
	}
	return nameStart, nameEnd, len(s)
}

// convertFolderType converts IMAP folder type to our folder type
func convertFolderType(t imapPkg.FolderType) folder.Type {
	switch t {
	case imapPkg.FolderTypeInbox:
		return folder.TypeInbox
	case imapPkg.FolderTypeSent:
		return folder.TypeSent
	case imapPkg.FolderTypeDrafts:
		return folder.TypeDrafts
	case imapPkg.FolderTypeTrash:
		return folder.TypeTrash
	case imapPkg.FolderTypeSpam:
		return folder.TypeSpam
	case imapPkg.FolderTypeArchive:
		return folder.TypeArchive
	case imapPkg.FolderTypeAll:
		return folder.TypeAll
	case imapPkg.FolderTypeStarred:
		return folder.TypeStarred
	default:
		return folder.TypeFolder
	}
}

// extractFolderName extracts the folder name from the full path
func extractFolderName(path, delimiter string) string {
	if delimiter == "" {
		return path
	}
	parts := strings.Split(path, delimiter)
	return parts[len(parts)-1]
}

// generateID generates a unique ID for attachments
func generateID() string {
	return fmt.Sprintf("%d", time.Now().UnixNano())
}
