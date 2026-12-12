package imap

import (
	"strings"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/rs/zerolog"
)

// hostRequiresIMAPID reports whether host is a Coremail/NetEase IMAP server
// known to reject LOGIN with "Unsafe Login" until the client identifies
// itself with the IMAP ID extension (RFC 2971). Ported from Aerion's fix
// for hkdb/aerion#457, adapted: Aerion learns a per-account flag after a
// failed login; postilaatikko instead matches known hosts up front, so no
// account schema change is needed and no ID is sent to other servers.
func hostRequiresIMAPID(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	for _, domain := range []string{"163.com", "126.com", "yeah.net", "188.com", "139.com"} {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return true
		}
	}
	return false
}

// sendIMAPID sends a minimal IMAP ID identification. Failures are logged
// and otherwise ignored: the subsequent LOGIN surfaces the real error.
func sendIMAPID(client *imapclient.Client, log zerolog.Logger) {
	if client == nil || !client.Caps().Has(imap.CapID) {
		return
	}
	if _, err := client.ID(&imap.IDData{
		Name:   "postilaatikko",
		Vendor: "github.com/ollisulopuisto/postilaatikko",
	}).Wait(); err != nil {
		log.Warn().Err(err).Msg("IMAP ID command failed")
		return
	}
	log.Debug().Msg("Sent IMAP ID")
}
