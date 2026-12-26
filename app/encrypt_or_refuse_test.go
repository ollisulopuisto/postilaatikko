package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/rs/zerolog"
	gokeyring "github.com/zalando/go-keyring"

	"github.com/ollisulopuisto/postilaatikko/internal/credentials"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/pgp"
	"github.com/ollisulopuisto/postilaatikko/internal/smime"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"
)

func newSecurityOps(t *testing.T) (*composeOps, *database.DB) {
	t.Helper()
	gokeyring.MockInit()
	dir := t.TempDir()
	db, err := database.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	creds, err := credentials.NewStore(db.DB, dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO accounts (id,name,email,imap_host,smtp_host,username) VALUES ('a','a','me@example.test','imap','smtp','a')"); err != nil {
		t.Fatal(err)
	}
	certs, keys := smime.NewStore(db.DB, zerolog.Nop()), pgp.NewStore(db.DB, zerolog.Nop())
	return &composeOps{
		smimeStore: certs, smimeSigner: smime.NewSigner(certs, creds, zerolog.Nop()), smimeEncryptor: smime.NewEncryptor(certs, creds, zerolog.Nop()),
		pgpStore: keys, pgpSigner: pgp.NewSigner(keys, creds, zerolog.Nop()), pgpEncryptor: pgp.NewEncryptor(keys, creds, zerolog.Nop()),
	}, db
}

func securityMail(change func(*smtp.ComposeMessage)) smtp.ComposeMessage {
	msg := smtp.ComposeMessage{
		From: smtp.Address{Address: "me@example.test"}, To: []smtp.Address{{Address: "anna@example.test"}},
		Subject: "Test", TextBody: "a secret",
	}
	change(&msg)
	return msg
}

func addPGPKey(t *testing.T, ops *composeOps, email string, key pgp.Key) {
	t.Helper()
	entity, err := openpgp.NewEntity("", "", email, nil)
	if err != nil {
		t.Fatal(err)
	}
	armored, err := pgp.ArmorPublicKey(entity)
	if err != nil {
		t.Fatal(err)
	}
	if key.AccountID == "" {
		if err := ops.pgpStore.CacheSenderKey(email, armored, "manual"); err != nil {
			t.Fatal(err)
		}
		return
	}
	key.Email, key.Fingerprint = email, email
	if err := ops.pgpStore.SaveKey(&key, armored); err != nil {
		t.Fatal(err)
	}
}

// A key can be deleted or expire after the mail was marked for encryption.
func TestMailMarkedForSecurityIsNeverSentWithoutIt(t *testing.T) {
	ops, _ := newSecurityOps(t)
	expired := time.Now().Add(-time.Hour)
	addPGPKey(t, ops, "me@example.test", pgp.Key{AccountID: "a", IsDefault: true, ExpiresAtKey: &expired})
	addPGPKey(t, ops, "anna@example.test", pgp.Key{})
	for name, change := range map[string]func(*smtp.ComposeMessage){
		"S/MIME encryption, no certificate": func(m *smtp.ComposeMessage) { m.EncryptMessage = true },
		"S/MIME signature, no certificate":  func(m *smtp.ComposeMessage) { m.SignMessage = true },
		"PGP encryption, expired key":       func(m *smtp.ComposeMessage) { m.PGPEncryptMessage = true },
		"PGP signature, expired key":        func(m *smtp.ComposeMessage) { m.PGPSignMessage = true },
	} {
		if raw, err := ops.prepareMessage("a", securityMail(change)); err == nil {
			t.Errorf("%s: no error; the mail would go out readable or unsigned: %v", name, strings.Contains(string(raw), "a secret"))
		}
	}
	// A rule alone does not stop the mail of an account that has no valid key.
	for _, set := range []func(string, string) error{ops.smimeStore.SetSignPolicy, ops.smimeStore.SetEncryptPolicy, ops.pgpStore.SetEncryptPolicy} {
		if err := set("a", "always"); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := ops.prepareMessage("a", securityMail(func(*smtp.ComposeMessage) {}))
	if err != nil || !strings.Contains(string(raw), "a secret") {
		t.Errorf("an ordinary mail must still go: %v", err)
	}
}

// The composer offers the key of the sender's address, which need not be the
// default key of the account.
func TestMailIsEncryptedWithTheKeyOfItsSender(t *testing.T) {
	ops, _ := newSecurityOps(t)
	addPGPKey(t, ops, "me@example.test", pgp.Key{AccountID: "a"})
	addPGPKey(t, ops, "anna@example.test", pgp.Key{})
	encrypted := func(name string, change func(*smtp.ComposeMessage)) {
		t.Helper()
		raw, err := ops.prepareMessage("a", securityMail(change))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if text := string(raw); strings.Contains(text, "a secret") || !strings.Contains(text, "BEGIN PGP MESSAGE") {
			t.Errorf("%s: the mail is readable", name)
		}
	}
	encrypted("marked by hand", func(m *smtp.ComposeMessage) { m.PGPEncryptMessage = true })
	if err := ops.pgpStore.SetEncryptPolicy("a", "always"); err != nil {
		t.Fatal(err)
	}
	encrypted("by the account's rule", func(*smtp.ComposeMessage) {})
}

// Without the account's rule nobody knows whether the mail must be encrypted.
func TestMailWaitsWhenTheRuleCannotBeRead(t *testing.T) {
	for _, column := range []string{"smime_sign_policy", "smime_encrypt_policy", "pgp_sign_policy", "pgp_encrypt_policy"} {
		ops, db := newSecurityOps(t)
		if _, err := db.Exec("ALTER TABLE accounts RENAME COLUMN " + column + " TO gone"); err != nil {
			t.Fatal(err)
		}
		if _, err := ops.prepareMessage("a", securityMail(func(*smtp.ComposeMessage) {})); err == nil {
			t.Errorf("%s cannot be read, and the mail goes out as if the rule were 'never'", column)
		}
	}
}

// The account's rule is where a mail starts from. Its writer can turn it off,
// and a mail is signed or encrypted one way, never with both.
func TestWriterCanTurnTheRulesOffForOneMail(t *testing.T) {
	ops, _ := newSecurityOps(t)
	addPGPKey(t, ops, "me@example.test", pgp.Key{AccountID: "a"})
	addPGPKey(t, ops, "anna@example.test", pgp.Key{})
	for _, set := range []func(string, string) error{ops.pgpStore.SetSignPolicy, ops.pgpStore.SetEncryptPolicy} {
		if err := set("a", "always"); err != nil {
			t.Fatal(err)
		}
	}
	// The test key has no secret part, so a mail that has to be signed fails.
	raw, err := ops.prepareMessage("a", securityMail(func(m *smtp.ComposeMessage) { m.SignRuleOff, m.EncryptRuleOff = true, true }))
	if err != nil || !strings.Contains(string(raw), "a secret") {
		t.Errorf("both turned off: %v\n%s", err, raw)
	}
	raw, err = ops.prepareMessage("a", securityMail(func(m *smtp.ComposeMessage) { m.SignRuleOff = true }))
	if err != nil || strings.Contains(string(raw), "a secret") {
		t.Errorf("only the signature turned off, and the mail is readable or did not go: %v", err)
	}
	if _, err = ops.prepareMessage("a", securityMail(func(m *smtp.ComposeMessage) { m.EncryptRuleOff = true })); err == nil {
		t.Error("only the encryption turned off, and the mail goes without a signature")
	}
	if raw, err = ops.prepareMessage("a", securityMail(func(m *smtp.ComposeMessage) { m.SignRuleOff, m.EncryptRuleOff, m.PGPEncryptMessage = true, true, true })); err != nil || strings.Contains(string(raw), "a secret") {
		t.Errorf("marked for encryption, and the mail is readable or did not go: %v", err)
	}
}

func TestMailIsProtectedOneWay(t *testing.T) {
	taken := []string{}
	step := func(name string, asked bool, policy string) securityStep {
		return securityStep{name, asked, func(string) (string, error) { return policy, nil }, func(string, string) (bool, error) { return true, nil },
			func(raw []byte) ([]byte, error) { taken = append(taken, name); return raw, nil }}
	}
	for _, c := range []struct {
		name            string
		smime, pgp      bool
		smimeRule, rule string
		want            string
	}{
		{"both rules", false, false, "always", "always", "S/MIME"},
		{"PGP by its rule", false, false, "never", "always", "PGP"},
		{"PGP by hand, S/MIME by rule", false, true, "always", "never", "PGP"},
		{"S/MIME by hand, PGP by rule", true, false, "never", "always", "S/MIME"},
		{"no rule", false, false, "never", "never", ""},
	} {
		taken = taken[:0]
		if _, err := protect("a", "me@example.test", nil, false, step("S/MIME", c.smime, c.smimeRule), step("PGP", c.pgp, c.rule)); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(taken, " and "); got != c.want {
			t.Errorf("%s: protected with %q, want %q", c.name, got, c.want)
		}
	}
}
