package pairing

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"errors"
)

// ExporterLabel is the TLS exporter label for the channel binding.
const ExporterLabel = "EXPORTER-postilaatikko-pairing-v1"

// ClaimPath is the helper route a desktop claims a code at.
const ClaimPath = "/v1/pairing/claim"

// MaxDeviceNameLen bounds the display name a desktop sends.
const MaxDeviceNameLen = 64

// ClaimRequest is the desktop's claim body.
type ClaimRequest struct {
	Version     int    `json:"version"`
	Lookup      string `json:"lookup"`
	DeviceName  string `json:"deviceName"`
	DeviceNonce string `json:"deviceNonce"`
	Proof       string `json:"proof"`
}

// ClaimResponse is the helper's answer to a valid claim.
type ClaimResponse struct {
	ClientID     string   `json:"clientId"`
	Token        string   `json:"token"`
	Capabilities []string `json:"capabilities"`
	Confirm      string   `json:"confirm"`
}

// ExporterContext binds the channel binding to the code version and lookup.
func ExporterContext(lookup [LookupSize]byte) []byte {
	return append([]byte{Version}, lookup[:]...)
}

// ChannelBinding derives the TLS exporter value for a connection.
func ChannelBinding(state tls.ConnectionState, lookup [LookupSize]byte) ([]byte, error) {
	if state.Version != tls.VersionTLS13 {
		return nil, errors.New("pairing requires TLS 1.3")
	}
	return state.ExportKeyingMaterial(ExporterLabel, ExporterContext(lookup), 32)
}

func lp(value []byte) []byte {
	out := make([]byte, 2, 2+len(value))
	binary.BigEndian.PutUint16(out, uint16(len(value)))
	return append(out, value...)
}

func mac(secret [SecretSize]byte, parts ...[]byte) []byte {
	h := hmac.New(sha256.New, secret[:])
	for _, part := range parts {
		h.Write(part)
	}
	return h.Sum(nil)
}

// ClaimProof is the desktop's proof of the secret on this TLS connection.
func ClaimProof(secret [SecretSize]byte, ekm []byte, lookup [LookupSize]byte, nonce []byte, deviceName string) []byte {
	return mac(secret, []byte("claim-v1"), ekm, lookup[:], nonce, lp([]byte(deviceName)))
}

// ConfirmMAC is the helper's proof of the secret and of the grant it issued.
func ConfirmMAC(secret [SecretSize]byte, ekm []byte, lookup [LookupSize]byte, nonce []byte, clientID, token string) []byte {
	tokenHash := sha256.Sum256([]byte(token))
	return mac(secret, []byte("confirm-v1"), ekm, lookup[:], nonce, lp([]byte(clientID)), tokenHash[:])
}

// CertificateFingerprint is the SHA-256 of a DER certificate.
func CertificateFingerprint(der []byte) [32]byte { return sha256.Sum256(der) }

// PinnedTLSConfig trusts exactly the certificate with the given fingerprint
// and requires TLS 1.3. WebPKI chain and host name are not used for identity.
func PinnedTLSConfig(fingerprint [32]byte) *tls.Config {
	return &tls.Config{
		MinVersion: tls.VersionTLS13,
		// Chain and name verification are replaced by the pin below.
		InsecureSkipVerify: true, //nolint:gosec // pinned leaf certificate is verified in VerifyConnection
		VerifyConnection: func(state tls.ConnectionState) error {
			if len(state.PeerCertificates) == 0 {
				return errors.New("helper presented no certificate")
			}
			got := CertificateFingerprint(state.PeerCertificates[0].Raw)
			if subtle.ConstantTimeCompare(got[:], fingerprint[:]) != 1 {
				return ErrCertificateMismatch
			}
			return nil
		},
	}
}

// ErrCertificateMismatch reports a helper certificate that does not match the pin.
var ErrCertificateMismatch = errors.New("helper TLS certificate does not match the paired fingerprint")

// LeafFingerprint returns the fingerprint of a loaded certificate's leaf.
func LeafFingerprint(certificate tls.Certificate) ([32]byte, error) {
	if len(certificate.Certificate) == 0 {
		return [32]byte{}, errors.New("certificate has no leaf")
	}
	if _, err := x509.ParseCertificate(certificate.Certificate[0]); err != nil {
		return [32]byte{}, err
	}
	return CertificateFingerprint(certificate.Certificate[0]), nil
}
