package osvault

import (
	"errors"
	"strconv"
	"sync"
	"testing"

	gokeyring "github.com/zalando/go-keyring"
)

func expect(t *testing.T, service, key, want string) {
	t.Helper()
	got, err := gokeyring.Get(service, key)
	if want == "" {
		if !errors.Is(err, gokeyring.ErrNotFound) {
			t.Fatalf("%s/%s = %q %v, want nothing", service, key, got, err)
		}
		return
	}
	if err != nil || got != want {
		t.Fatalf("%s/%s = %q %v, want %q", service, key, got, err, want)
	}
}

func TestReadsCopyAnEarlierItemOnce(t *testing.T) {
	gokeyring.MockInit()
	if err := gokeyring.Set(legacyService, "k", "old"); err != nil {
		t.Fatal(err)
	}
	if got, err := Get("k"); err != nil || got != "old" {
		t.Fatalf("Get = %q %v", got, err)
	}
	expect(t, Service, "k", "old")
	expect(t, legacyService, "k", "old") // an earlier version still works

	if err := gokeyring.Set(Service, "k", "new"); err != nil {
		t.Fatal(err)
	}
	if got, err := Get("k"); err != nil || got != "new" {
		t.Fatalf("an item under both names = %q %v, want the current one", got, err)
	}
}

func TestChangesReachAnEarlierItemButNeverCreateOne(t *testing.T) {
	gokeyring.MockInit()
	if err := Set("fresh", "1"); err != nil {
		t.Fatal(err)
	}
	expect(t, legacyService, "fresh", "")
	if err := gokeyring.Set(legacyService, "k", "old"); err != nil {
		t.Fatal(err)
	}
	if err := Set("k", "new"); err != nil {
		t.Fatal(err)
	}
	expect(t, Service, "k", "new")
	expect(t, legacyService, "k", "new")
}

// A deleted secret must not come back from under the earlier name.
func TestDeleteRemovesBoth(t *testing.T) {
	for name, services := range map[string][]string{"both": {Service, legacyService}, "earlier only": {legacyService}, "current only": {Service}} {
		t.Run(name, func(t *testing.T) {
			gokeyring.MockInit()
			for _, service := range services {
				if err := gokeyring.Set(service, "k", "secret"); err != nil {
					t.Fatal(err)
				}
			}
			if err := Delete("k"); err != nil {
				t.Fatal(err)
			}
			if _, err := Get("k"); !errors.Is(err, ErrNotFound) {
				t.Fatalf("after delete: %v", err)
			}
			if err := Delete("k"); !errors.Is(err, ErrNotFound) {
				t.Fatalf("deleting nothing: %v", err)
			}
		})
	}
}

func TestAKeyringThatFailsIsReported(t *testing.T) {
	broken := errors.New("locked")
	gokeyring.MockInitWithError(broken)
	t.Cleanup(gokeyring.MockInit)
	if _, err := Get("k"); !errors.Is(err, broken) {
		t.Fatalf("Get = %v", err)
	}
	if err := Set("k", "v"); !errors.Is(err, broken) {
		t.Fatalf("Set = %v", err)
	}
	if err := Delete("k"); !errors.Is(err, broken) {
		t.Fatalf("Delete = %v", err)
	}
}

// Accounts sign in side by side, and each opens the keyring.
func TestManyCanUseTheKeyringAtOnce(t *testing.T) {
	gokeyring.MockInit()
	var wg sync.WaitGroup
	for worker := range 8 {
		wg.Go(func() {
			key := strconv.Itoa(worker)
			for i := range 500 {
				want := strconv.Itoa(i)
				if err := Set(key, want); err != nil {
					t.Errorf("Set: %v", err)
				}
				if got, err := Get(key); err != nil || got != want {
					t.Errorf("Get = %q %v, want %q", got, err, want)
				}
				if err := Delete(key); err != nil {
					t.Errorf("Delete: %v", err)
				}
			}
		})
	}
	wg.Wait()
}

// A read that is copying an earlier item must not bring back a secret that is
// deleted in the meantime.
func TestAReadDoesNotBringBackADeletedSecret(t *testing.T) {
	gokeyring.MockInit()
	for i := range 2000 {
		if err := gokeyring.Set(legacyService, "k", "old"); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		wg.Go(func() { _, _ = Get("k") })
		wg.Go(func() { _ = Delete("k") })
		wg.Wait()
		if got, err := Get("k"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("round %d: after delete Get = %q %v", i, got, err)
		}
	}
}
