// Package pairing implements the one-time code that pairs a desktop with a
// helper on another computer (docs/plans/2026-11-25-helper-pairing-protocol.md).
//
// The helper prints a short-lived code carrying its mailbox API address, the
// SHA-256 of its TLS leaf certificate and a 128-bit secret. The desktop pins
// the certificate, proves knowledge of the secret bound to the TLS session,
// verifies the helper's confirmation and receives a device grant.
package pairing

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"
)

const (
	// Version is the code and handshake version.
	Version = 1
	// SecretSize is the length of the shared pairing secret in bytes.
	SecretSize = 16
	// LookupSize is the length of the public code identifier in bytes.
	LookupSize = 16
	// MaxLifetime bounds how long a code stays valid.
	MaxLifetime = 15 * time.Minute

	codePrefix    = "PLK"
	checksumSize  = 4
	maxAddressLen = 255
)

// crockford is Crockford's base32 alphabet (no I, L, O, U).
var crockford = base32.NewEncoding("0123456789ABCDEFGHJKMNPQRSTVWXYZ").WithPadding(base32.NoPadding)

// Code is the decoded content of a pairing code.
type Code struct {
	Address    string
	CertSHA256 [32]byte
	Secret     [SecretSize]byte
	Expiry     time.Time
}

var (
	// ErrMalformed reports a code that cannot be decoded.
	ErrMalformed = errors.New("pairing code is not valid; copy it again from the helper")
	// ErrExpired reports a code past its expiry.
	ErrExpired = errors.New("pairing code has expired; create a new one on the helper")
)

// NewCode creates a code with a fresh random secret.
func NewCode(address string, certSHA256 [32]byte, lifetime time.Duration, now time.Time) (Code, error) {
	if lifetime <= 0 || lifetime > MaxLifetime {
		lifetime = MaxLifetime
	}
	if err := validateAddress(address); err != nil {
		return Code{}, err
	}
	code := Code{Address: address, CertSHA256: certSHA256, Expiry: now.Add(lifetime).Truncate(time.Second)}
	if _, err := rand.Read(code.Secret[:]); err != nil {
		return Code{}, fmt.Errorf("generate pairing secret: %w", err)
	}
	return code, nil
}

func validateAddress(address string) error {
	host, port, err := net.SplitHostPort(address)
	if err != nil || host == "" || port == "" || len(address) > maxAddressLen || strings.ContainsAny(address, " /\\@?#") {
		return fmt.Errorf("pairing address must be host:port, got %q", address)
	}
	return nil
}

// Lookup returns the public identifier derived from the secret.
func (c Code) Lookup() [LookupSize]byte { return LookupFor(c.Secret) }

// LookupFor derives the public identifier for a secret.
func LookupFor(secret [SecretSize]byte) [LookupSize]byte {
	sum := sha256.Sum256(append([]byte("postilaatikko-pairing-lookup-v1"), secret[:]...))
	var lookup [LookupSize]byte
	copy(lookup[:], sum[:LookupSize])
	return lookup
}

// Encode renders the code as text: a prefix and Crockford base32 groups.
func (c Code) Encode() string {
	var payload bytes.Buffer
	payload.WriteByte(Version)
	_ = binary.Write(&payload, binary.BigEndian, uint64(c.Expiry.Unix()))
	payload.Write(c.CertSHA256[:])
	payload.Write(c.Secret[:])
	payload.WriteByte(byte(len(c.Address)))
	payload.WriteString(c.Address)
	sum := sha256.Sum256(payload.Bytes())
	payload.Write(sum[:checksumSize])
	encoded := crockford.EncodeToString(payload.Bytes())
	groups := []string{codePrefix}
	for len(encoded) > 0 {
		n := min(5, len(encoded))
		groups = append(groups, encoded[:n])
		encoded = encoded[n:]
	}
	return strings.Join(groups, "-")
}

// Decode parses a code. It tolerates whitespace, case and the Crockford
// look-alike letters, and rejects a bad checksum, an unknown version or an
// expired code.
func Decode(text string, now time.Time) (Code, error) {
	trimmed := strings.ToUpper(strings.TrimSpace(text))
	if !strings.HasPrefix(trimmed, codePrefix) {
		return Code{}, ErrMalformed
	}
	normalized := strings.Map(func(r rune) rune {
		switch r {
		case '-', ' ', '\t', '\r', '\n':
			return -1
		case 'I', 'L':
			return '1'
		case 'O':
			return '0'
		}
		return r
	}, strings.TrimPrefix(trimmed, codePrefix))
	raw, err := crockford.DecodeString(normalized)
	if err != nil || len(raw) < 1+8+32+SecretSize+1+checksumSize {
		return Code{}, ErrMalformed
	}
	body, checksum := raw[:len(raw)-checksumSize], raw[len(raw)-checksumSize:]
	sum := sha256.Sum256(body)
	if !bytes.Equal(sum[:checksumSize], checksum) {
		return Code{}, ErrMalformed
	}
	if body[0] != Version {
		return Code{}, fmt.Errorf("pairing code version %d is not supported by this desktop", body[0])
	}
	var code Code
	offset := 1
	code.Expiry = time.Unix(int64(binary.BigEndian.Uint64(body[offset:offset+8])), 0)
	offset += 8
	copy(code.CertSHA256[:], body[offset:offset+32])
	offset += 32
	copy(code.Secret[:], body[offset:offset+SecretSize])
	offset += SecretSize
	addressLen := int(body[offset])
	offset++
	if len(body) != offset+addressLen {
		return Code{}, ErrMalformed
	}
	code.Address = string(body[offset:])
	if err := validateAddress(code.Address); err != nil {
		return Code{}, ErrMalformed
	}
	if !now.Before(code.Expiry) {
		return Code{}, ErrExpired
	}
	if code.Expiry.Sub(now) > MaxLifetime+time.Minute {
		return Code{}, ErrMalformed
	}
	return code, nil
}
