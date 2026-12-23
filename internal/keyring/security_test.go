package keyring

import (
	"errors"
	"github.com/ollisulopuisto/postilaatikko/internal/osvault"
	"strings"
	"testing"
)

func TestKeyringUnavailableRedactsBackendDetails(t *testing.T) {
	err := keyringFailure("failed to store password", errors.New("D-Bus internal-secret-payload"))
	if strings.Contains(err.Error(), "internal-secret") || !strings.Contains(err.Error(), "desktop session") {
		t.Fatal(err)
	}
	if osvault.Service != "postilaatikko" {
		t.Fatal("generic service")
	}
}
