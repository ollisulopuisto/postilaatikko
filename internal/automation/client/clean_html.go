package client

import (
	"runtime"
	"sync"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/email/replycontent"
)

func (c *Client) clean(html *string) {
	if c.cleanHTML != nil && *html != "" {
		*html = c.cleanHTML(*html)
	}
}

func (c *Client) cleanBlocks(result *replycontent.Result) {
	if result == nil {
		return
	}
	for i := range result.Blocks {
		// Only blocks marked as plain text are shown as text.
		if result.Blocks[i].Format != replycontent.PartText {
			c.clean(&result.Blocks[i].Content)
		}
	}
}

func (c *Client) cleanIdentities(identities []*account.Identity) {
	for _, identity := range identities {
		if identity != nil {
			c.clean(&identity.SignatureHTML)
		}
	}
}

// cleanContents works on several messages at once, so that opening a long
// conversation takes as long as its largest message, not the sum of them.
func (c *Client) cleanContents(contents []v1.ThreadContent) {
	if c.cleanHTML == nil {
		return
	}
	var wait sync.WaitGroup
	slots := make(chan struct{}, runtime.GOMAXPROCS(0))
	for i := range contents {
		wait.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			if contents[i].Message != nil {
				c.clean(&contents[i].Message.BodyHTML)
			}
			c.cleanBlocks(contents[i].Extracted)
		})
	}
	wait.Wait()
}
