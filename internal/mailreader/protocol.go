// Package mailreader reads mail in a separate process.
//
// Mail is written by strangers, and taking it apart is where a flaw is most
// likely. The process that does it here gets the bytes of one mail over a pipe
// and answers with its texts and attachments. It has no mailbox, no passwords,
// no files and no network, so a mail that takes it over gains nothing but its
// own text.
package mailreader

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/ollisulopuisto/postilaatikko/internal/email/reactions"
)

// Command is the hidden helper subcommand that runs Serve.
const Command = "read-mail"

const (
	opRead  = 'r' // a whole mail
	opClean = 'c' // HTML only: Gmail's API delivers mail already taken apart

	maxRequest = 64 << 20  // mail is cut at 50 MB before it gets here
	maxAnswer  = 192 << 20 // the same mail as base64, twice over
)

// hello is the first answer: the process is ready, and how far it is locked.
type hello struct {
	Locked bool   `json:"locked"`
	Detail string `json:"detail,omitempty"`
}

// answer is JSON and not gob, which is not made for hostile input. Texts are
// bytes, because JSON would change text that is not valid UTF-8.
type answer struct {
	HTML           []byte          `json:"html,omitempty"`
	Text           []byte          `json:"text,omitempty"`
	Attachments    []attachment    `json:"attachments,omitempty"`
	HasAttachments bool            `json:"hasAttachments,omitempty"`
	Reaction       *reactions.Info `json:"reaction,omitempty"`
	ReactionTarget string          `json:"reactionTarget,omitempty"`
	Unsafe         bool            `json:"unsafe,omitempty"`
	// Signed and encrypted mail is kept whole. The process only says so; the
	// helper uses the bytes it already has.
	SMIME          bool `json:"smime,omitempty"`
	SMIMEEncrypted bool `json:"smimeEncrypted,omitempty"`
	PGP            bool `json:"pgp,omitempty"`
	PGPEncrypted   bool `json:"pgpEncrypted,omitempty"`
}

type attachment struct {
	Filename    []byte `json:"filename"`
	ContentType string `json:"contentType"`
	ContentID   string `json:"contentId,omitempty"`
	Size        int    `json:"size"`
	Inline      bool   `json:"inline,omitempty"`
	Content     []byte `json:"content,omitempty"`
}

func writeRequest(w io.Writer, op byte, payload []byte) error {
	if len(payload) > maxRequest {
		return errors.New("mail is too large to read")
	}
	header := binary.BigEndian.AppendUint32([]byte{op}, uint32(len(payload))) //nolint:gosec // checked above
	if _, err := w.Write(header); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}

func readRequest(r io.Reader) (op byte, payload []byte, err error) {
	var header [5]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return 0, nil, err
	}
	payload, err = readSized(r, binary.BigEndian.Uint32(header[1:]), maxRequest)
	return header[0], payload, err
}

func writeAnswer(w io.Writer, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if len(data) > maxAnswer {
		return errors.New("answer is too large")
	}
	if _, err := w.Write(binary.BigEndian.AppendUint32(nil, uint32(len(data)))); err != nil { //nolint:gosec // checked above
		return err
	}
	_, err = w.Write(data)
	return err
}

func readAnswer(r io.Reader, value any) error {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return err
	}
	data, err := readSized(r, binary.BigEndian.Uint32(header[:]), maxAnswer)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, value)
}

// readSized grows with what arrives, so a false length costs no memory.
func readSized(r io.Reader, size uint32, limit int) ([]byte, error) {
	if int64(size) > int64(limit) {
		return nil, fmt.Errorf("%d bytes is over the limit", size)
	}
	data, err := io.ReadAll(io.LimitReader(r, int64(size)))
	if err == nil && len(data) != int(size) {
		err = io.ErrUnexpectedEOF
	}
	return data, err
}
