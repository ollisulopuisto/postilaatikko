package mailreader

import (
	"errors"
	"io"

	mailSync "github.com/ollisulopuisto/postilaatikko/internal/sync"
)

// Serve is the reading process: it locks itself, then answers one request at a
// time until its input closes.
func Serve(in io.Reader, out io.Writer, lock func() error) error {
	first := hello{Locked: true}
	if err := lock(); err != nil {
		first = hello{Detail: err.Error()}
	}
	engine := mailSync.NewEngine(nil, nil, nil, nil, nil)
	if err := writeAnswer(out, first); err != nil {
		return err
	}
	for {
		op, payload, err := readRequest(in)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		var result answer
		switch op {
		case opRead:
			result = toAnswer(engine.ParseDecryptedBody(payload, ""))
		case opClean:
			result.HTML = []byte(engine.CleanHTML(string(payload)))
		default:
			return errors.New("unknown request")
		}
		if err := writeAnswer(out, result); err != nil {
			return err
		}
	}
}

func toAnswer(body *mailSync.ParsedBody) answer {
	result := answer{
		HTML: []byte(body.BodyHTML), Text: []byte(body.BodyText), HasAttachments: body.HasAttachments,
		Reaction: body.Reaction, ReactionTarget: body.ReactionTarget, Unsafe: body.UnsafeContent,
		SMIME: body.SMIMERawBody != nil, SMIMEEncrypted: body.SMIMEEncrypted,
		PGP: body.PGPRawBody != nil, PGPEncrypted: body.PGPEncrypted,
	}
	for _, a := range body.Attachments {
		result.Attachments = append(result.Attachments, attachment{
			Filename: []byte(a.Filename), ContentType: a.ContentType, ContentID: a.ContentID, Size: a.Size, Inline: a.IsInline, Content: a.Content,
		})
	}
	return result
}
