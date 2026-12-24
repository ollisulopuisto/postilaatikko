package app

import (
	"path/filepath"
	"testing"

	"github.com/rs/zerolog"
	gokeyring "github.com/zalando/go-keyring"

	"github.com/ollisulopuisto/postilaatikko/internal/credentials"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/pgp"
	"github.com/ollisulopuisto/postilaatikko/internal/smime"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"
)

// A draft marked for encryption must not be stored readable because the key is
// missing. The same fault was fixed in Aerion v0.3.7.
func TestDraftIsNotSavedReadableWhenEncryptionFails(t *testing.T) {
	gokeyring.MockInit()
	dir := t.TempDir()
	db, err := database.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	creds, err := credentials.NewStore(db.DB, dir)
	if err != nil {
		t.Fatal(err)
	}
	ops := &draftOps{
		smimeEncryptor: smime.NewEncryptor(smime.NewStore(db.DB, zerolog.Nop()), creds, zerolog.Nop()),
		pgpEncryptor:   pgp.NewEncryptor(pgp.NewStore(db.DB, zerolog.Nop()), creds, zerolog.Nop()),
	}
	for name, msg := range map[string]smtp.ComposeMessage{
		"S/MIME": {TextBody: "secret", EncryptMessage: true},
		"PGP":    {TextBody: "secret", PGPEncryptMessage: true},
	} {
		if result, err := ops.encryptDraftBody("no-key", "me@example.test", msg); err == nil {
			t.Errorf("%s: no error, and the draft would hold %q", name, result.bodyText)
		}
	}
	if result, err := ops.encryptDraftBody("no-key", "me@example.test", smtp.ComposeMessage{TextBody: "plain"}); err != nil || result.bodyText != "plain" {
		t.Errorf("an ordinary draft must still save: %+v, %v", result, err)
	}
}
