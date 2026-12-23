package gmail

import (
	"context"
	"net/http"
	"net/url"
	"strings"
)

// File names an attachment without its content.
type File struct {
	Name, ContentType string
	Size              int
}

// MessageFiles are the attachments of one message.
type MessageFiles struct {
	ID    string
	Files []File
}

type wireFilePart struct {
	Filename string `json:"filename"`
	MimeType string `json:"mimeType"`
	Headers  []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"headers"`
	Body struct {
		Size int `json:"size"`
	} `json:"body"`
	Parts []wireFilePart `json:"parts"`
}

// fileFields asks for part names, types and sizes only: Gmail then sends
// neither message text nor file content.
var fileFields = func() string {
	const part = "filename,mimeType,headers,body/size"
	fields := part
	for range 6 {
		fields = part + ",parts(" + fields + ")"
	}
	return "id,payload(" + fields + ")"
}()

// Files lists the attachments of the given messages by name, preserving the
// input order. Pictures embedded in the text are left out.
func (c *Client) Files(ctx context.Context, ids []string) ([]MessageFiles, error) {
	return fetchEach(ctx, ids, func(ctx context.Context, id string) (*MessageFiles, error) {
		var response struct {
			ID      string       `json:"id"`
			Payload wireFilePart `json:"payload"`
		}
		if err := c.do(ctx, http.MethodGet, "/messages/"+url.PathEscape(id), url.Values{"format": {"full"}, "fields": {fileFields}}, nil, &response); err != nil {
			return nil, err
		}
		return &MessageFiles{ID: id, Files: response.Payload.files(nil)}, nil
	})
}

func (p wireFilePart) files(found []File) []File {
	if p.Filename != "" && !p.embedded() {
		found = append(found, File{Name: p.Filename, ContentType: p.MimeType, Size: p.Body.Size})
	}
	for _, child := range p.Parts {
		found = child.files(found)
	}
	return found
}

// embedded reports a picture that the message text shows in place.
func (p wireFilePart) embedded() bool {
	inline, referenced := false, false
	for _, h := range p.Headers {
		switch strings.ToLower(h.Name) {
		case "content-disposition":
			inline = strings.HasPrefix(strings.ToLower(strings.TrimSpace(h.Value)), "inline")
		case "content-id":
			referenced = h.Value != ""
		}
	}
	return inline && referenced
}
