package helpercmd

import (
	"bytes"
	"context"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/pairing"
)

func TestOwnerDeviceCapabilitiesAreKnownAndManageAccounts(t *testing.T) {
	manage := false
	for _, capability := range ownerDeviceCapabilities() {
		if !capability.Known() {
			t.Fatalf("unknown capability %q", capability)
		}
		manage = manage || capability == "account.manage"
	}
	if !manage {
		t.Fatal("paired desktops must be able to add accounts")
	}
}

func TestSplitAddress(t *testing.T) {
	for input, want := range map[string]string{
		"helper.tailnet.ts.net": "helper.tailnet.ts.net|8029",
		"10.0.0.5:9000":         "10.0.0.5|9000",
		"[fd7a::1]:8029":        "fd7a::1|8029",
	} {
		host, port, err := splitAddress(input)
		if err != nil || host+"|"+port != want {
			t.Fatalf("splitAddress(%q) = %q %q %v, want %s", input, host, port, err, want)
		}
	}
	for _, bad := range []string{"", "user@host", "https://host/x"} {
		if _, _, err := splitAddress(bad); err == nil {
			t.Fatalf("splitAddress(%q) accepted", bad)
		}
	}
}

func TestPairCodeUsesSavedAddressAndHelperCertificate(t *testing.T) {
	data := t.TempDir()
	_, _, fingerprint, err := pairing.EnsureSelfSigned(apiTLSDirectory(data), []string{"helper.example"})
	if err != nil {
		t.Fatal(err)
	}
	if err := issuePairingCode(context.Background(), data, "", "", time.Minute, false, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "setup") {
		t.Fatalf("missing address error = %v", err)
	}
	var out bytes.Buffer
	if err := issuePairingCode(context.Background(), data, "helper.example", "", time.Minute, false, &out); err != nil {
		t.Fatal(err)
	}
	code, err := pairing.Decode(regexp.MustCompile(`PLK-[0-9A-Z-]+`).FindString(out.String()), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if code.Address != "helper.example:8029" || code.CertSHA256 != fingerprint {
		t.Fatalf("code = %+v", code)
	}
	if !pairing.NewStore(pairingDirectory(data)).Live() {
		t.Fatal("code not live for the running helper")
	}
}
