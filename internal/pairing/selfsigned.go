package pairing

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
)

// SelfSignedPaths returns the certificate and key paths under dir.
func SelfSignedPaths(dir string) (certPath, keyPath string) {
	return filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
}

// EnsureSelfSigned loads the helper's self-signed API certificate from dir, or
// creates one when none exists. Desktops pin its fingerprint through pairing,
// so its names are informational and an existing certificate is never
// replaced (that would break every paired desktop).
func EnsureSelfSigned(dir string, hosts []string) (certPath, keyPath string, fingerprint [32]byte, err error) {
	certPath, keyPath = SelfSignedPaths(dir)
	if certificate, loadErr := tls.LoadX509KeyPair(certPath, keyPath); loadErr == nil {
		fingerprint, err = LeafFingerprint(certificate)
		return certPath, keyPath, fingerprint, err
	} else if _, statErr := os.Stat(certPath); !errors.Is(statErr, fs.ErrNotExist) {
		return "", "", fingerprint, fmt.Errorf("existing helper certificate in %s cannot be loaded: %w", dir, loadErr)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", fingerprint, fmt.Errorf("create certificate directory: %w", err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", fingerprint, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return "", "", fingerprint, err
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "Postilaatikko helper"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.AddDate(20, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	for _, host := range hosts {
		if ip := net.ParseIP(host); ip != nil {
			template.IPAddresses = append(template.IPAddresses, ip)
		} else if host != "" {
			template.DNSNames = append(template.DNSNames, host)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return "", "", fingerprint, err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return "", "", fingerprint, err
	}
	if err := writeNewPrivateFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})); err != nil {
		return "", "", fingerprint, err
	}
	if err := writeNewPrivateFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})); err != nil {
		_ = os.Remove(keyPath)
		return "", "", fingerprint, err
	}
	return certPath, keyPath, CertificateFingerprint(der), nil
}

// CertificateFileFingerprint returns the fingerprint of the leaf in a PEM file.
func CertificateFileFingerprint(certPath string) ([32]byte, error) {
	data, err := os.ReadFile(certPath)
	if err != nil {
		return [32]byte{}, err
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		return [32]byte{}, fmt.Errorf("%s holds no PEM certificate", certPath)
	}
	if _, err := x509.ParseCertificate(block.Bytes); err != nil {
		return [32]byte{}, err
	}
	return CertificateFingerprint(block.Bytes), nil
}

func writeNewPrivateFile(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}
