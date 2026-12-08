package gmail

import (
	"context"
	"fmt"
	"net/http"
)

// SendAs is one Gmail "Send mail as" address (users.settings.sendAs). Listing
// them works with the full-mail scope the account already holds; no settings
// consent is needed to read.
type SendAs struct {
	SendAsEmail        string `json:"sendAsEmail"`
	DisplayName        string `json:"displayName,omitempty"`
	ReplyToAddress     string `json:"replyToAddress,omitempty"`
	IsPrimary          bool   `json:"isPrimary,omitempty"`
	IsDefault          bool   `json:"isDefault,omitempty"`
	VerificationStatus string `json:"verificationStatus,omitempty"`
}

// ListSendAs returns the account's send-as aliases, the primary address included.
func (c *Client) ListSendAs(ctx context.Context) ([]SendAs, error) {
	var response struct {
		SendAs []SendAs `json:"sendAs"`
	}
	if err := c.do(ctx, http.MethodGet, "/settings/sendAs", nil, nil, &response); err != nil {
		return nil, err
	}
	if len(response.SendAs) > 1000 {
		return nil, fmt.Errorf("Gmail send-as list exceeds limit")
	}
	return response.SendAs, nil
}
