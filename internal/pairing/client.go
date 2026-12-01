package pairing

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

// SelfRevokePath lets a grant revoke itself (used when confirmation fails).
const SelfRevokePath = "/v1/clients/self/revoke"

// Paired is the verified outcome of a claim.
type Paired struct {
	Endpoint     string
	ClientID     string
	Token        string
	Capabilities []string
	CertSHA256   [32]byte
}

// ErrNoLiveCode reports a helper with no claimable code.
var ErrNoLiveCode = errors.New("the helper has no active pairing code; create a new one and try again")

// ErrRejected reports a claim the helper refused.
var ErrRejected = errors.New("the helper rejected this code; it may be used, expired or mistyped. Create a new code and try again")

// ErrConfirmFailed reports a helper response that failed mutual confirmation.
var ErrConfirmFailed = errors.New("the helper's reply could not be verified; nothing was saved")

// Claim pairs with the helper named in code. It pins the helper's certificate,
// binds its proof to this TLS session, and verifies the helper's confirmation
// before returning the grant. On a failed confirmation it revokes the grant
// it received, best effort.
func Claim(ctx context.Context, code Code, deviceName string) (*Paired, error) {
	return claim(ctx, code, deviceName, claimOverrides{})
}

// claimOverrides lets tests forge the lookup or channel binding.
type claimOverrides struct {
	lookup  *[LookupSize]byte
	binding []byte
}

func claim(ctx context.Context, code Code, deviceName string, overrides claimOverrides) (*Paired, error) {
	if !time.Now().Before(code.Expiry) {
		return nil, ErrExpired
	}
	if len([]rune(deviceName)) > MaxDeviceNameLen {
		deviceName = string([]rune(deviceName)[:MaxDeviceNameLen])
	}
	host, _, _ := net.SplitHostPort(code.Address)
	config := PinnedTLSConfig(code.CertSHA256)
	config.ServerName = host
	dialer := &tls.Dialer{NetDialer: &net.Dialer{Timeout: 15 * time.Second}, Config: config}
	rawConn, err := dialer.DialContext(ctx, "tcp", code.Address)
	if err != nil {
		if errors.Is(err, ErrCertificateMismatch) {
			return nil, ErrCertificateMismatch
		}
		return nil, fmt.Errorf("could not reach the helper at %s: %w", code.Address, err)
	}
	conn := rawConn.(*tls.Conn)
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	}
	lookup := code.Lookup()
	if overrides.lookup != nil {
		lookup = *overrides.lookup
	}
	ekm, err := ChannelBinding(conn.ConnectionState(), lookup)
	if err != nil {
		return nil, err
	}
	if overrides.binding != nil {
		ekm = overrides.binding
	}
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	body, err := json.Marshal(ClaimRequest{
		Version: Version, Lookup: hex.EncodeToString(lookup[:]), DeviceName: deviceName,
		DeviceNonce: hex.EncodeToString(nonce),
		Proof:       hex.EncodeToString(ClaimProof(code.Secret, ekm, lookup, nonce, deviceName)),
	})
	if err != nil {
		return nil, err
	}
	endpoint := "https://" + code.Address
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+ClaimPath, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Close = true
	if err := request.Write(conn); err != nil {
		return nil, fmt.Errorf("send pairing claim: %w", err)
	}
	response, err := http.ReadResponse(bufio.NewReader(conn), request)
	if err != nil {
		return nil, fmt.Errorf("read pairing reply: %w", err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	if err != nil {
		return nil, fmt.Errorf("read pairing reply: %w", err)
	}
	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusNotFound:
		return nil, ErrNoLiveCode
	case http.StatusTooManyRequests:
		return nil, errors.New("too many pairing attempts at the helper; wait a minute and try again")
	case http.StatusBadRequest:
		return nil, fmt.Errorf("the helper refused the request; its allowed host name must match %q", host)
	default:
		return nil, ErrRejected
	}
	var reply ClaimResponse
	if err := json.Unmarshal(data, &reply); err != nil || reply.ClientID == "" || reply.Token == "" {
		return nil, ErrConfirmFailed
	}
	confirm, err := hex.DecodeString(reply.Confirm)
	if err != nil || !hmac.Equal(confirm, ConfirmMAC(code.Secret, ekm, lookup, nonce, reply.ClientID, reply.Token)) {
		revokeCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if revokeErr := RevokeSelf(revokeCtx, endpoint, code.CertSHA256, reply.Token); revokeErr != nil {
			return nil, fmt.Errorf("%w; revoke client %s on the helper with `postilaatikko-helper api-client revoke --client %s`", ErrConfirmFailed, reply.ClientID, reply.ClientID)
		}
		return nil, ErrConfirmFailed
	}
	return &Paired{Endpoint: endpoint, ClientID: reply.ClientID, Token: reply.Token, Capabilities: reply.Capabilities, CertSHA256: code.CertSHA256}, nil
}

// PinnedTransport is an HTTP transport that trusts only the pinned certificate.
func PinnedTransport(fingerprint [32]byte) *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.TLSClientConfig = PinnedTLSConfig(fingerprint)
	transport.ForceAttemptHTTP2 = true
	return transport
}

// RevokeSelf asks the helper to revoke the grant that authenticates the call.
func RevokeSelf(ctx context.Context, endpoint string, fingerprint [32]byte, token string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+SelfRevokePath, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := (&http.Client{Transport: PinnedTransport(fingerprint), Timeout: 10 * time.Second}).Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusNoContent {
		return fmt.Errorf("self-revoke returned %d", response.StatusCode)
	}
	return nil
}
