package app

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/pairing"
	"github.com/ollisulopuisto/postilaatikko/internal/settings"
)

// PairingCodePreview is what the desktop shows before it connects: where the
// code points, so the user can recognise their own helper.
type PairingCodePreview struct {
	Address     string `json:"address"`
	Fingerprint string `json:"fingerprint"`
	ExpiresAt   string `json:"expiresAt"`
}

// PreviewMailboxPairingCode decodes a pairing code without connecting.
func (a *App) PreviewMailboxPairingCode(code string) (PairingCodePreview, error) {
	decoded, err := pairing.Decode(code, time.Now())
	if err != nil {
		return PairingCodePreview{}, err
	}
	return PairingCodePreview{
		Address:     decoded.Address,
		Fingerprint: formatFingerprint(decoded.CertSHA256),
		ExpiresAt:   decoded.Expiry.Format(time.RFC3339),
	}, nil
}

func formatFingerprint(fingerprint [32]byte) string {
	text := strings.ToUpper(hex.EncodeToString(fingerprint[:8]))
	parts := make([]string, 0, 4)
	for i := 0; i < len(text); i += 4 {
		parts = append(parts, text[i:i+4])
	}
	return strings.Join(parts, " ")
}

// PairRemoteMailboxService pairs this desktop with a helper on another
// computer using the one-time code the helper printed. It replaces creating an
// API client on the helper and copying its token by hand. The resulting grant
// includes account management, so accounts can then be added from this GUI.
func (a *App) PairRemoteMailboxService(code, deviceName string) (MailboxServiceStatus, error) {
	if a.mailboxService == nil || a.settingsStore == nil {
		return MailboxServiceStatus{ErrorCode: "service_unavailable"}, errors.New("mailbox service is not initialized")
	}
	decoded, err := pairing.Decode(code, time.Now())
	if err != nil {
		return MailboxServiceStatus{ErrorCode: "invalid_pairing_code", Message: err.Error()}, err
	}
	deviceName = strings.TrimSpace(deviceName)
	if deviceName == "" {
		if host, hostErr := os.Hostname(); hostErr == nil {
			deviceName = host
		}
	}
	ctx, cancel := context.WithTimeout(a.helperCommandContext(), 45*time.Second)
	defer cancel()
	paired, err := pairing.Claim(ctx, decoded, deviceName)
	if err != nil {
		return MailboxServiceStatus{ErrorCode: "pairing_failed", Message: err.Error()}, err
	}
	discard := func() {
		revokeCtx, revokeCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer revokeCancel()
		_ = pairing.RevokeSelf(revokeCtx, paired.Endpoint, paired.CertSHA256, paired.Token)
	}
	endpoint, err := validateMailboxServiceEndpoint(paired.Endpoint)
	if err != nil {
		discard()
		return MailboxServiceStatus{ErrorCode: "invalid_endpoint", Message: err.Error()}, err
	}
	credential := desktopMailboxCredential{ClientID: paired.ClientID, Token: paired.Token, CertSHA256: hex.EncodeToString(paired.CertSHA256[:])}
	var transport http.RoundTripper = pairing.PinnedTransport(paired.CertSHA256)
	if a.mailboxService.transport != nil {
		transport = a.mailboxService.transport
	}
	capabilities, err := newMailboxAPIClientAtWithTimeout(endpoint, paired.Token, mailboxRemoteAPIRequestTimeout, transport).GetCapabilities(ctx)
	if err != nil || capabilities == nil || capabilities.Version != v1.Version ||
		!hasCapability(capabilities.Capabilities, v1.CapabilityMailRead) || !hasCapability(capabilities.Capabilities, v1.CapabilityMailBodyFetch) {
		discard()
		err := errors.New("paired, but the helper did not accept the new grant; check that this desktop and the helper run the same version")
		return MailboxServiceStatus{ErrorCode: "capability_mismatch", Message: err.Error()}, err
	}
	encoded, err := json.Marshal(credential)
	if err != nil {
		discard()
		return MailboxServiceStatus{ErrorCode: "configuration_failed"}, err
	}
	oldEndpoint, err := a.settingsStore.Get(settings.KeyMailboxServiceEndpoint)
	if err != nil {
		discard()
		return MailboxServiceStatus{ErrorCode: "configuration_failed"}, err
	}
	if err := a.settingsStore.Set(settings.KeyMailboxServiceEndpoint, endpoint); err != nil {
		discard()
		return MailboxServiceStatus{ErrorCode: "configuration_failed"}, err
	}
	if err := a.mailboxService.keyring.SetSecret(desktopRemoteMailboxSecretName, string(encoded)); err != nil {
		_ = a.settingsStore.Set(settings.KeyMailboxServiceEndpoint, oldEndpoint)
		discard()
		return MailboxServiceStatus{ErrorCode: "credential_storage_failed"}, errors.New("could not store the helper credential in the OS keyring")
	}
	a.mailboxService.setRemoteCredential(endpoint, credential)
	return a.GetMailboxServiceStatus(), nil
}
