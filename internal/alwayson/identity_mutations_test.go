package alwayson

import (
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
)

// The desktop adds Gmail "send as" addresses through the helper. Each call
// names the owning account and never reaches another account's identity.
func TestHelperIdentityMutationsStayInTheirAccount(t *testing.T) {
	r := missingIdentityRuntime(t)
	created, err := r.CreateIdentity("a", account.IdentityConfig{Email: "dst@iki.fi", Name: "Olli Sulopuisto"})
	if err != nil || created.Email != "dst@iki.fi" || created.AccountID != "a" {
		t.Fatalf("CreateIdentity = %#v, %v", created, err)
	}
	if _, err := r.UpdateIdentity("b", created.ID, account.IdentityConfig{Email: "x@iki.fi", Name: "X"}); err == nil {
		t.Fatal("updated another account's identity")
	}
	if err := r.DeleteIdentity("b", created.ID); err == nil {
		t.Fatal("deleted another account's identity")
	}
	updated, err := r.UpdateIdentity("a", created.ID, account.IdentityConfig{Email: "dst@iki.fi", Name: "Olli S"})
	if err != nil || updated.Name != "Olli S" {
		t.Fatalf("UpdateIdentity = %#v, %v", updated, err)
	}
	if err := r.SetDefaultIdentity("a", created.ID); err != nil {
		t.Fatalf("SetDefaultIdentity: %v", err)
	}
	identities, err := r.accounts.GetIdentities("a")
	if err != nil {
		t.Fatal(err)
	}
	var isDefault bool
	for _, identity := range identities {
		if identity.ID == created.ID {
			isDefault = identity.IsDefault
		}
	}
	if !isDefault {
		t.Fatalf("identity %s is not the default: %#v", created.ID, identities)
	}
}
