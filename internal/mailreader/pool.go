package mailreader

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/ollisulopuisto/postilaatikko/internal/message"
	mailSync "github.com/ollisulopuisto/postilaatikko/internal/sync"
)

const (
	readTimeout  = 30 * time.Second
	startTimeout = 15 * time.Second
	idleTimeout  = time.Minute
	// A mail that did take over the process could change how later ones look.
	// A fresh process now and then bounds that; starting one takes a moment.
	mailsPerProcess = 50
	processes       = 2
)

// Pool runs the reading processes. It implements sync.BodyReader.
type Pool struct {
	command func() *exec.Cmd
	slots   chan struct{}
	timeout time.Duration

	mu     sync.Mutex
	idle   []*process
	closed bool
}

// NewPool makes a pool whose processes are started with command.
func NewPool(command func() *exec.Cmd) *Pool {
	return &Pool{command: command, slots: make(chan struct{}, processes), timeout: readTimeout}
}

type process struct {
	command *exec.Cmd
	in      io.WriteCloser
	out     io.ReadCloser
	hello   hello
	used    int
	expiry  *time.Timer
}

func (p *process) stop() {
	_ = p.in.Close()
	_ = p.command.Process.Kill()
	_ = p.command.Wait()
}

// within runs one exchange and ends the process if it takes too long.
func (p *process) within(limit time.Duration, exchange func() error) error {
	expired := false
	var mu sync.Mutex
	timer := time.AfterFunc(limit, func() {
		mu.Lock()
		expired = true
		mu.Unlock()
		_ = p.command.Process.Kill()
	})
	err := exchange()
	timer.Stop()
	mu.Lock()
	defer mu.Unlock()
	if expired {
		return errTooSlow
	}
	return err
}

var errTooSlow = errors.New("reading the mail took too long")

func (pool *Pool) start() (*process, error) {
	command := pool.command()
	in, err := command.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := command.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := command.Start(); err != nil {
		return nil, err
	}
	p := &process{command: command, in: in, out: out}
	if err := p.within(startTimeout, func() error { return readAnswer(p.out, &p.hello) }); err != nil {
		p.stop()
		return nil, err
	}
	return p, nil
}

func (pool *Pool) take() (p *process, fresh bool, err error) {
	pool.mu.Lock()
	if pool.closed {
		pool.mu.Unlock()
		return nil, false, errors.New("closed")
	}
	if n := len(pool.idle); n > 0 {
		p = pool.idle[n-1]
		pool.idle = pool.idle[:n-1]
		p.expiry.Stop()
		pool.mu.Unlock()
		return p, false, nil
	}
	pool.mu.Unlock()
	p, err = pool.start()
	return p, true, err
}

func (pool *Pool) give(p *process) {
	pool.mu.Lock()
	defer pool.mu.Unlock()
	if pool.closed || p.used >= mailsPerProcess {
		go p.stop()
		return
	}
	p.expiry = time.AfterFunc(idleTimeout, func() { pool.expire(p) })
	pool.idle = append(pool.idle, p)
}

func (pool *Pool) expire(p *process) {
	pool.mu.Lock()
	defer pool.mu.Unlock()
	for i, other := range pool.idle {
		if other == p {
			pool.idle = append(pool.idle[:i], pool.idle[i+1:]...)
			go p.stop()
			return
		}
	}
}

// Close ends all processes. Requests that are running finish first.
func (pool *Pool) Close() {
	pool.mu.Lock()
	idle := pool.idle
	pool.idle, pool.closed = nil, true
	pool.mu.Unlock()
	for _, p := range idle {
		p.expiry.Stop()
		p.stop()
	}
}

func (pool *Pool) ask(op byte, payload []byte) (*answer, error) {
	pool.slots <- struct{}{}
	defer func() { <-pool.slots }()
	for {
		p, fresh, err := pool.take()
		if err != nil {
			return nil, fmt.Errorf("%w: %w", mailSync.ErrBodyReaderUnavailable, err)
		}
		var result answer
		p.used++
		err = p.within(pool.timeout, func() error {
			if err := writeRequest(p.in, op, payload); err != nil {
				return err
			}
			return readAnswer(p.out, &result)
		})
		if err == nil {
			pool.give(p)
			return &result, nil
		}
		p.stop()
		// A waiting process may have died of something else. A new one that
		// fails, or any that is too slow, fails because of this mail.
		if fresh || errors.Is(err, errTooSlow) {
			return nil, err
		}
	}
}

// Check starts a process and reads a small mail. It reports whether the
// process is locked, and why not.
func (pool *Pool) Check() (locked bool, detail string, err error) {
	result, err := pool.ask(opRead, []byte("Content-Type: text/html\r\n\r\n<p>ok</p><script>no</script>"))
	if err != nil {
		return false, "", err
	}
	if string(result.HTML) != "<p>ok</p>" {
		return false, "", errors.New("the reading process gave a wrong answer")
	}
	pool.mu.Lock()
	defer pool.mu.Unlock()
	if len(pool.idle) == 0 {
		return false, "", errors.New("the reading process ended")
	}
	first := pool.idle[0].hello
	return first.Locked, first.Detail, nil
}

// CleanHTML cleans HTML that arrived without its mail.
func (pool *Pool) CleanHTML(html string) (string, error) {
	result, err := pool.ask(opClean, []byte(html))
	if err != nil {
		return "", err
	}
	return string(result.HTML), nil
}

// ReadBody takes a mail apart. The HTML in the result is clean.
func (pool *Pool) ReadBody(raw []byte, messageID string) (*mailSync.ParsedBody, error) {
	result, err := pool.ask(opRead, raw)
	if err != nil {
		return nil, err
	}
	body := &mailSync.ParsedBody{
		BodyHTML: string(result.HTML), BodyText: string(result.Text), HasAttachments: result.HasAttachments,
		Reaction: result.Reaction, ReactionTarget: result.ReactionTarget, UnsafeContent: result.Unsafe,
		SMIMEEncrypted: result.SMIMEEncrypted, PGPEncrypted: result.PGPEncrypted,
	}
	if result.SMIME {
		body.SMIMERawBody = raw
	}
	if result.PGP {
		body.PGPRawBody = raw
	}
	for _, a := range result.Attachments {
		// Names and links to the message are the helper's to give: the process
		// must not be able to point at another message's attachment.
		body.Attachments = append(body.Attachments, &message.Attachment{
			ID: uuid.NewString(), MessageID: messageID, Filename: string(a.Filename), ContentType: a.ContentType,
			ContentID: a.ContentID, Size: max(a.Size, 0), IsInline: a.Inline, Content: a.Content,
		})
	}
	return body, nil
}
