package mailreader

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	mailSync "github.com/ollisulopuisto/postilaatikko/internal/sync"
)

// The reading process in these tests is this test binary, started again.
func TestMain(m *testing.M) {
	noLock := func() error { return nil }
	switch os.Getenv("MAILREADER_TEST") {
	case "":
		os.Exit(m.Run())
	case "serve":
		if err := Serve(os.Stdin, os.Stdout, noLock); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "faulty": // stands for a mail that crashes or stalls the process
		_ = writeAnswer(os.Stdout, hello{Locked: true})
		_, payload, _ := readRequest(os.Stdin)
		switch {
		case bytes.Contains(payload, []byte("crash")):
			os.Exit(3)
		case bytes.Contains(payload, []byte("stall")):
			time.Sleep(time.Hour)
		case bytes.Contains(payload, []byte("huge")):
			_, _ = os.Stdout.Write([]byte{0xff, 0xff, 0xff, 0xff})
			_, _ = io.Copy(io.Discard, os.Stdin)
		}
		_ = writeAnswer(os.Stdout, answer{Text: []byte("fine")})
	case "broken":
		os.Exit(1)
	}
	os.Exit(0)
}

func pool(t testing.TB, mode string) *Pool {
	t.Helper()
	p := NewPool(func() *exec.Cmd {
		command := exec.Command(os.Args[0])
		command.Env = []string{"MAILREADER_TEST=" + mode}
		command.Stderr = os.Stderr
		return command
	})
	t.Cleanup(p.Close)
	return p
}

func mail(lines ...string) []byte { return []byte(strings.Join(lines, "\r\n")) }

func fixtures() map[string][]byte {
	image := base64.StdEncoding.EncodeToString([]byte("not really a picture"))
	return map[string][]byte{
		"plain":      mail("Content-Type: text/plain; charset=iso-8859-1", "Content-Transfer-Encoding: quoted-printable", "", "p=E4iv=E4=E4"),
		"html":       mail("Content-Type: text/html; charset=utf-8", "", `<p onclick="x()">hei</p><script>x()</script><form><input></form>`),
		"mixed":      mail("Content-Type: multipart/mixed; boundary=b", "", "--b", "Content-Type: multipart/alternative; boundary=c", "", "--c", "Content-Type: text/plain", "", "hei", "--c", "Content-Type: text/html", "", "<p>hei</p>", "--c--", "--b", "Content-Type: image/png", "Content-ID: <logo@x>", "Content-Transfer-Encoding: base64", "", image, "--b", `Content-Type: application/pdf; name="=?UTF-8?Q?p=C3=A4=C3=A4t=C3=B6s.pdf?="`, "Content-Disposition: attachment", "", "%PDF", "--b--"),
		"smime":      mail("Content-Type: application/pkcs7-mime; smime-type=enveloped-data", "", "AAAA"),
		"pgp":        mail(`Content-Type: multipart/encrypted; protocol="application/pgp-encrypted"; boundary=b`, "", "--b", "", "x", "--b--"),
		"pgp signed": mail(`Content-Type: multipart/signed; protocol="application/pgp-signature"; boundary=b`, "", "--b", "Content-Type: text/plain", "", "signed", "--b", "Content-Type: application/pgp-signature", "", "x", "--b--"),
		"reaction":   mail("In-Reply-To: <a@example.test>", "Content-Type: multipart/alternative; boundary=b", "", "--b", "Content-Type: text/plain", "Content-Disposition: reaction", "", "👍", "--b--"),
		"encoding":   mail("Content-Type: text/plain", "Content-Transfer-Encoding: x-odd", "", "hei"),
		"bytes":      []byte("no header at all \xff\xfe\x00 bytes"),
		"empty":      nil,
	}
}

// Reading in another process must not change a single mail.
func TestReadsTheSameAsInOneProcess(t *testing.T) {
	p := pool(t, "serve")
	engine := mailSync.NewEngine(nil, nil, nil, nil, nil)
	for name, raw := range fixtures() {
		want := engine.ParseDecryptedBody(raw, "m")
		got, err := p.ReadBody(raw, "m")
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if len(got.Attachments) != len(want.Attachments) {
			t.Errorf("%s: %d attachments, want %d", name, len(got.Attachments), len(want.Attachments))
			continue
		}
		seen := map[string]bool{}
		for i := range got.Attachments {
			if id := got.Attachments[i].ID; id == "" || seen[id] {
				t.Errorf("%s: attachment id %q is empty or repeated", name, id)
			}
			seen[got.Attachments[i].ID] = true
			want.Attachments[i].ID = got.Attachments[i].ID
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %+v\nwant %+v", name, got, want)
		}
	}
	clean, err := p.CleanHTML(`<b>a</b><script>x()</script>`)
	if err != nil || clean != "<b>a</b>" {
		t.Errorf("CleanHTML = %q, %v", clean, err)
	}
	if locked, detail, err := p.Check(); !locked || detail != "" || err != nil {
		t.Errorf("Check = %v %q %v", locked, detail, err)
	}
}

func TestOneBadMailDoesNotStopOthers(t *testing.T) {
	p := pool(t, "faulty")
	p.timeout = 2 * time.Second
	for _, bad := range []string{"crash", "stall", "huge"} {
		start := time.Now()
		_, err := p.ReadBody([]byte(bad), "m")
		if err == nil || errors.Is(err, mailSync.ErrBodyReaderUnavailable) {
			t.Errorf("%s: err = %v, want a failure of this mail", bad, err)
		}
		if took := time.Since(start); took > 10*time.Second {
			t.Errorf("%s took %v", bad, took)
		}
		got, err := p.ReadBody([]byte("good"), "m")
		if err != nil || got.BodyText != "fine" {
			t.Errorf("after %s: %+v, %v", bad, got, err)
		}
	}
}

func TestSaysWhenItCannotStart(t *testing.T) {
	for name, p := range map[string]*Pool{
		"ends at once": pool(t, "broken"),
		"no program":   NewPool(func() *exec.Cmd { return exec.Command("/nonexistent/program") }),
	} {
		if _, err := p.ReadBody(nil, "m"); !errors.Is(err, mailSync.ErrBodyReaderUnavailable) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestReplacesProcessesAndServesManyAtOnce(t *testing.T) {
	p := pool(t, "serve")
	raw := fixtures()["mixed"]
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			for range mailsPerProcess / 2 {
				if got, err := p.ReadBody(raw, "m"); err != nil || got.BodyText != "hei" {
					t.Errorf("%+v, %v", got, err)
					return
				}
			}
		})
	}
	wait.Wait()
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.idle) > processes {
		t.Errorf("%d processes wait", len(p.idle))
	}
	for _, one := range p.idle {
		if one.used >= mailsPerProcess {
			t.Errorf("a process was used %d times", one.used)
		}
	}
}

func BenchmarkRead(b *testing.B) {
	html := "<table>" + strings.Repeat(`<tr><td style="padding:0"><a href="https://example.test/a">Lorem ipsum</a></td></tr>`, 1200) + "</table>"
	raw := mail("Content-Type: text/html", "", html)
	b.Run("same process", func(b *testing.B) {
		engine := mailSync.NewEngine(nil, nil, nil, nil, nil)
		for b.Loop() {
			engine.ParseDecryptedBody(raw, "m")
		}
	})
	b.Run("own process", func(b *testing.B) {
		p := pool(b, "serve")
		for b.Loop() {
			if _, err := p.ReadBody(raw, "m"); err != nil {
				b.Fatal(err)
			}
		}
	})
}
