package pairing

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// MaxFailures is the number of wrong proofs after which a code is deleted.
const MaxFailures = 5

const (
	pendingFileName = "pairing-code.json"
	resultFileName  = "pairing-result.json"
)

// Store keeps the single live code in a private file in the helper's data
// directory. The `pair-code` command writes it; the running helper reads,
// counts failures on and consumes it. A file instead of a database table keeps
// the helper schema unchanged; the running helper is the only consumer, and it
// serializes claims in its handler.
type Store struct {
	dir string
	now func() time.Time
}

type pendingCode struct {
	Lookup   string    `json:"lookup"`
	Secret   string    `json:"secret"`
	Expiry   time.Time `json:"expiry"`
	Failures int       `json:"failures"`
}

// Result records a completed pairing for the waiting `pair-code` command.
type Result struct {
	Lookup     string    `json:"lookup"`
	DeviceName string    `json:"deviceName"`
	ClientID   string    `json:"clientId"`
	PairedAt   time.Time `json:"pairedAt"`
}

// NewStore returns a store rooted at dir (created 0700 on first write).
func NewStore(dir string) *Store { return &Store{dir: dir, now: time.Now} }

func (s *Store) pendingPath() string { return filepath.Join(s.dir, pendingFileName) }
func (s *Store) resultPath() string  { return filepath.Join(s.dir, resultFileName) }

// Issue creates a new code and replaces any previous one.
func (s *Store) Issue(address string, certSHA256 [32]byte, lifetime time.Duration) (Code, error) {
	code, err := NewCode(address, certSHA256, lifetime, s.now())
	if err != nil {
		return Code{}, err
	}
	lookup := code.Lookup()
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return Code{}, fmt.Errorf("create pairing directory: %w", err)
	}
	if err := os.Remove(s.resultPath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Code{}, fmt.Errorf("clear previous pairing result: %w", err)
	}
	if err := writePrivateJSON(s.pendingPath(), pendingCode{
		Lookup: hex.EncodeToString(lookup[:]), Secret: hex.EncodeToString(code.Secret[:]), Expiry: code.Expiry,
	}); err != nil {
		return Code{}, err
	}
	return code, nil
}

// load returns the live pending code, deleting it when expired or exhausted.
func (s *Store) load() (*pendingCode, [SecretSize]byte, bool) {
	var secret [SecretSize]byte
	data, err := os.ReadFile(s.pendingPath())
	if err != nil {
		return nil, secret, false
	}
	var pending pendingCode
	if json.Unmarshal(data, &pending) != nil {
		s.discard()
		return nil, secret, false
	}
	raw, decodeErr := hex.DecodeString(pending.Secret)
	if decodeErr != nil || len(raw) != SecretSize || !s.now().Before(pending.Expiry) || pending.Failures >= MaxFailures {
		s.discard()
		return nil, secret, false
	}
	copy(secret[:], raw)
	return &pending, secret, true
}

func (s *Store) discard() { _ = os.Remove(s.pendingPath()) }

// Live reports whether an unused, unexpired code exists. It deletes an
// expired code it finds, so the raw secret does not outlive its expiry.
func (s *Store) Live() bool {
	_, _, ok := s.load()
	return ok
}

// Sweep removes an expired code.
func (s *Store) Sweep() { s.load() }

func (s *Store) recordFailure(pending *pendingCode) {
	pending.Failures++
	if pending.Failures >= MaxFailures {
		s.discard()
		return
	}
	if err := writePrivateJSON(s.pendingPath(), *pending); err != nil {
		s.discard()
	}
}

func (s *Store) consume() error {
	if err := os.Remove(s.pendingPath()); err != nil {
		return fmt.Errorf("consume pairing code: %w", err)
	}
	return nil
}

func (s *Store) recordResult(result Result) {
	_ = writePrivateJSON(s.resultPath(), result)
}

// WaitResult returns the pairing result for lookup once it exists.
func (s *Store) WaitResult(lookup [LookupSize]byte) (*Result, bool) {
	data, err := os.ReadFile(s.resultPath())
	if err != nil {
		return nil, false
	}
	var result Result
	if json.Unmarshal(data, &result) != nil || result.Lookup != hex.EncodeToString(lookup[:]) {
		return nil, false
	}
	return &result, true
}

func writePrivateJSON(path string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".pairing-*")
	if err != nil {
		return fmt.Errorf("write pairing state: %w", err)
	}
	tempPath := temp.Name()
	defer func() { _ = os.Remove(tempPath) }()
	if err := temp.Chmod(0o600); err != nil {
		temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempPath, path)
}
