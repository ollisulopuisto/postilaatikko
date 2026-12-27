package account

import (
	"errors"
	"testing"
)

func TestAnAddressHasToBeAnAddress(t *testing.T) {
	for email, want := range map[string]error{
		"user@example.com": nil, "user+tag@mail.example.com": nil, "user@localhost": nil, "käyttäjä@example.com": nil,
		" user@example.com ": nil, "": ErrEmailRequired, "  ": ErrEmailRequired,
		"userexample.com": ErrEmailInvalid, "user@": ErrEmailInvalid, "@example.com": ErrEmailInvalid,
		"us\ner@example.com": ErrEmailInvalid, "user@example.com\r\nBcc: other@example.com": ErrEmailInvalid,
		"user@example.com<script>": ErrEmailInvalid, "User <user@example.com>": ErrEmailInvalid,
	} {
		config := AccountConfig{Name: "Test", DisplayName: "Test", Email: email, IMAPHost: "imap.example.com", SMTPHost: "smtp.example.com", Username: "user"}
		if err := config.Validate(); !errors.Is(err, want) {
			t.Errorf("account %q: %v, want %v", email, err, want)
		}
		identity := IdentityConfig{Name: "Test", Email: email}
		if err := identity.Validate(); !errors.Is(err, want) {
			t.Errorf("identity %q: %v, want %v", email, err, want)
		}
	}
	config := AccountConfig{Name: "Test", DisplayName: "Test", Email: " user@example.com ", IMAPHost: "i", SMTPHost: "s", Username: "u"}
	if err := config.Validate(); err != nil || config.Email != "user@example.com" {
		t.Errorf("spaces around the address stay: %q %v", config.Email, err)
	}
}
