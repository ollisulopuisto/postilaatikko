package pairing

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCodeRoundTrip(t *testing.T) {
	now := time.Now()
	cert := CertificateFingerprint([]byte("leaf"))
	code, err := NewCode("helper.example:8029", cert, 10*time.Minute, now)
	if err != nil {
		t.Fatal(err)
	}
	text := code.Encode()
	if !strings.HasPrefix(text, "PLK-") {
		t.Fatalf("code %q lacks prefix", text)
	}
	// Lower case, stray whitespace and look-alike letters still decode.
	messy := " " + strings.ToLower(text) + "\n"
	decoded, err := Decode(messy, now)
	if err != nil {
		t.Fatalf("Decode = %v", err)
	}
	if decoded.Address != code.Address || decoded.CertSHA256 != code.CertSHA256 || decoded.Secret != code.Secret || !decoded.Expiry.Equal(code.Expiry) {
		t.Fatalf("round trip mismatch: %+v vs %+v", decoded, code)
	}
}

func TestDecodeRejectsTamperedExpiredAndMalformed(t *testing.T) {
	now := time.Now()
	code, err := NewCode("10.0.0.5:8029", [32]byte{1}, 5*time.Minute, now)
	if err != nil {
		t.Fatal(err)
	}
	text := code.Encode()
	last := text[len(text)-1]
	replacement := byte('0')
	if last == '0' {
		replacement = '1'
	}
	if _, err := Decode(text[:len(text)-1]+string(replacement), now); !errors.Is(err, ErrMalformed) {
		t.Fatalf("tampered code error = %v, want ErrMalformed", err)
	}
	if _, err := Decode(text, now.Add(6*time.Minute)); !errors.Is(err, ErrExpired) {
		t.Fatalf("expired code error = %v, want ErrExpired", err)
	}
	for _, bad := range []string{"", "PLK-", "hello", "PLK-ZZZZZ"} {
		if _, err := Decode(bad, now); err == nil {
			t.Fatalf("Decode(%q) succeeded", bad)
		}
	}
	if _, err := NewCode("no-port", [32]byte{}, time.Minute, now); err == nil {
		t.Fatal("address without port accepted")
	}
}

type testHelper struct {
	store   *Store
	handler *Handler
	url     string
	address string
	cert    [32]byte
	issued  atomic.Int32
	revoked atomic.Int32
	logs    *bytes.Buffer
}

// startHelper serves the claim handler behind TLS 1.3 with a self-signed
// certificate, the same way the automation server mounts it.
func startHelper(t *testing.T, confirmOverride func(*ClaimResponse)) *testHelper {
	t.Helper()
	dir := t.TempDir()
	certPath, keyPath, fingerprint, err := EnsureSelfSigned(filepath.Join(dir, "tls"), []string{"127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		t.Fatal(err)
	}
	h := &testHelper{store: NewStore(dir), cert: fingerprint}
	h.handler = NewHandler(h.store, func(name string) (string, string, []string, error) {
		n := h.issued.Add(1)
		return "client-" + string(rune('0'+n)), "token-secret-" + name, []string{"mail.read"}, nil
	})
	mux := http.NewServeMux()
	mux.HandleFunc(SelfRevokePath, func(w http.ResponseWriter, r *http.Request) {
		h.revoked.Add(1)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc(ClaimPath, func(w http.ResponseWriter, r *http.Request) {
		if !h.handler.Live() {
			http.Error(w, "unauthenticated", http.StatusUnauthorized)
			return
		}
		if confirmOverride == nil {
			h.handler.ServeHTTP(w, r)
			return
		}
		recorder := &captureWriter{header: http.Header{}}
		h.handler.ServeHTTP(recorder, r)
		if recorder.status == http.StatusOK {
			var reply ClaimResponse
			_ = jsonUnmarshal(recorder.body.Bytes(), &reply)
			confirmOverride(&reply)
			writeClaimJSON(w, http.StatusOK, reply)
			return
		}
		w.WriteHeader(recorder.status)
		_, _ = w.Write(recorder.body.Bytes())
	})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: mux, TLSConfig: &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS13}}
	go func() { _ = server.ServeTLS(listener, "", "") }()
	t.Cleanup(func() { _ = server.Close() })
	h.address = listener.Addr().String()
	h.url = "https://" + h.address
	return h
}

type captureWriter struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (c *captureWriter) Header() http.Header         { return c.header }
func (c *captureWriter) WriteHeader(status int)      { c.status = status }
func (c *captureWriter) Write(p []byte) (int, error) { return c.body.Write(p) }

func (h *testHelper) issue(t *testing.T) Code {
	t.Helper()
	code, err := h.store.Issue(h.address, h.cert, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return code
}

func TestClaimPairsOnceAndConsumesCode(t *testing.T) {
	h := startHelper(t, nil)
	code := h.issue(t)
	paired, err := Claim(context.Background(), code, "Laptop")
	if err != nil {
		t.Fatalf("Claim = %v", err)
	}
	if paired.Token != "token-secret-Laptop" || paired.CertSHA256 != h.cert || paired.Endpoint != h.url {
		t.Fatalf("unexpected pairing %+v", paired)
	}
	if h.store.Live() {
		t.Fatal("code still live after use")
	}
	if result, ok := h.store.WaitResult(code.Lookup()); !ok || result.DeviceName != "Laptop" {
		t.Fatalf("pairing result = %+v, %v", result, ok)
	}
	if _, err := Claim(context.Background(), code, "Laptop"); !errors.Is(err, ErrNoLiveCode) {
		t.Fatalf("reused code error = %v, want ErrNoLiveCode", err)
	}
	if h.issued.Load() != 1 {
		t.Fatalf("issued %d grants, want 1", h.issued.Load())
	}
}

func TestConcurrentClaimsYieldOneGrant(t *testing.T) {
	h := startHelper(t, nil)
	code := h.issue(t)
	var wg sync.WaitGroup
	var successes atomic.Int32
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := Claim(context.Background(), code, "Laptop"); err == nil {
				successes.Add(1)
			}
		}()
	}
	wg.Wait()
	if successes.Load() != 1 || h.issued.Load() != 1 {
		t.Fatalf("successes=%d issued=%d, want 1/1", successes.Load(), h.issued.Load())
	}
}

func TestWrongSecretFailsUniformlyAndCodeDiesAfterFiveFailures(t *testing.T) {
	h := startHelper(t, nil)
	code := h.issue(t)
	wrong := code
	wrong.Secret[0] ^= 0xff
	// The wrong secret changes the lookup; keep the real lookup to hit the code.
	for i := range MaxFailures {
		err := claimWithLookup(t, wrong, code.Lookup())
		if !errors.Is(err, ErrRejected) {
			t.Fatalf("attempt %d: %v, want ErrRejected", i+1, err)
		}
	}
	if h.store.Live() {
		t.Fatal("code survived five failures")
	}
	if _, err := Claim(context.Background(), code, "Laptop"); !errors.Is(err, ErrNoLiveCode) {
		t.Fatalf("after lockout: %v, want ErrNoLiveCode", err)
	}
}

func TestUnknownLookupDoesNotBurnFailures(t *testing.T) {
	h := startHelper(t, nil)
	code := h.issue(t)
	stranger, _ := NewCode(code.Address, code.CertSHA256, time.Minute, time.Now())
	for range MaxFailures + 2 {
		if _, err := Claim(context.Background(), stranger, "x"); !errors.Is(err, ErrRejected) {
			t.Fatalf("stranger claim = %v, want ErrRejected", err)
		}
	}
	if _, err := Claim(context.Background(), code, "Laptop"); err != nil {
		t.Fatalf("real claim after strangers = %v", err)
	}
}

func TestRelayedProofIsRejected(t *testing.T) {
	h := startHelper(t, nil)
	code := h.issue(t)
	// A proof bound to some other channel binding value must fail.
	err := claimWithBinding(t, code, bytes.Repeat([]byte{7}, 32))
	if !errors.Is(err, ErrRejected) {
		t.Fatalf("relayed proof = %v, want ErrRejected", err)
	}
}

func TestCertificateMismatchAbortsBeforeRequest(t *testing.T) {
	h := startHelper(t, nil)
	code := h.issue(t)
	code.CertSHA256[0] ^= 1
	if _, err := Claim(context.Background(), code, "Laptop"); !errors.Is(err, ErrCertificateMismatch) {
		t.Fatalf("pin mismatch = %v, want ErrCertificateMismatch", err)
	}
	if h.issued.Load() != 0 || !h.store.Live() {
		t.Fatal("pin mismatch reached the helper")
	}
}

func TestBadConfirmIsDiscardedAndRevoked(t *testing.T) {
	h := startHelper(t, func(reply *ClaimResponse) { reply.Confirm = hex.EncodeToString(make([]byte, 32)) })
	code := h.issue(t)
	if _, err := Claim(context.Background(), code, "Laptop"); !errors.Is(err, ErrConfirmFailed) {
		t.Fatalf("bad confirm = %v, want ErrConfirmFailed", err)
	}
	if h.revoked.Load() != 1 {
		t.Fatalf("self-revoke calls = %d, want 1", h.revoked.Load())
	}
}

func TestTLS12IsRejected(t *testing.T) {
	h := startHelper(t, nil)
	h.issue(t)
	config := PinnedTLSConfig(h.cert)
	config.MinVersion, config.MaxVersion = tls.VersionTLS12, tls.VersionTLS12
	conn, err := tls.Dial("tcp", h.address, config)
	if err == nil {
		conn.Close()
		t.Fatal("TLS 1.2 handshake succeeded")
	}
}

func TestExpiredCodeIsSweptFromDisk(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	if _, err := store.Issue("127.0.0.1:1", [32]byte{}, time.Minute); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, pendingFileName))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("pending file mode = %v, %v", info, err)
	}
	store.now = func() time.Time { return time.Now().Add(2 * time.Minute) }
	store.Sweep()
	if _, err := os.Stat(filepath.Join(dir, pendingFileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expired code still on disk: %v", err)
	}
}

func TestSelfSignedIsStable(t *testing.T) {
	dir := t.TempDir()
	_, keyPath, first, err := EnsureSelfSigned(dir, []string{"helper.example", "10.0.0.5"})
	if err != nil {
		t.Fatal(err)
	}
	_, _, second, err := EnsureSelfSigned(dir, []string{"other"})
	if err != nil || first != second {
		t.Fatalf("certificate changed on reload: %v", err)
	}
	if info, _ := os.Stat(keyPath); info.Mode().Perm() != 0o600 {
		t.Fatalf("key mode %v", info.Mode().Perm())
	}
}

func claimWithLookup(t *testing.T, code Code, lookup [LookupSize]byte) error {
	t.Helper()
	_, err := claim(context.Background(), code, "Laptop", claimOverrides{lookup: &lookup})
	return err
}

func claimWithBinding(t *testing.T, code Code, binding []byte) error {
	t.Helper()
	_, err := claim(context.Background(), code, "Laptop", claimOverrides{binding: binding})
	return err
}

func jsonUnmarshal(data []byte, value any) error { return json.Unmarshal(data, value) }
