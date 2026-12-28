package automation

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/logging"
)

const (
	phoneCodeLifetime    = 15 * time.Minute
	phoneClaimsPerMinute = 10
	maxPhoneClaimBytes   = 4 << 10
)

// phoneCapabilities is all that a phone may do.
var phoneCapabilities = []v1.Capability{v1.CapabilityScheduleRead, v1.CapabilityScheduleWrite}

// phoneCodes holds the one code a phone can use now, as a digest and in memory
// only: after a restart of the helper the owner makes a new one. The code is
// 128 random bits and travels inside HTTPS, so a guess is hopeless; the limit
// only keeps guessing cheap to refuse.
type phoneCodes struct {
	mu     sync.Mutex
	now    func() time.Time
	digest [sha256.Size]byte
	expiry time.Time // zero: no code

	window time.Time
	claims int
}

func (p *phoneCodes) issue() (v1.PhoneCode, error) {
	secret := make([]byte, 16)
	if _, err := rand.Read(secret); err != nil {
		return v1.PhoneCode{}, err
	}
	code := base64.RawURLEncoding.EncodeToString(secret)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.digest, p.expiry = sha256.Sum256([]byte(code)), p.now().Add(phoneCodeLifetime).UTC()
	return v1.PhoneCode{Code: code, ExpiresAt: p.expiry}, nil
}

func (p *phoneCodes) live() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.now().Before(p.expiry)
}

// allow counts one claim against the limit.
func (p *phoneCodes) allow() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if now := p.now(); now.Sub(p.window) >= time.Minute {
		p.window, p.claims = now, 0
	}
	p.claims++
	return p.claims <= phoneClaimsPerMinute
}

// use ends the code if it is the right one.
func (p *phoneCodes) use(code string) bool {
	digest := sha256.Sum256([]byte(code))
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.now().Before(p.expiry) || subtle.ConstantTimeCompare(digest[:], p.digest[:]) != 1 {
		return false
	}
	p.digest, p.expiry = [sha256.Size]byte{}, time.Time{}
	return true
}

func (s *Server) mountPhoneRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/phones/code", s.handlePhoneCode)
	mux.HandleFunc("GET /v1/phones", s.handlePhones)
	mux.HandleFunc("DELETE /v1/phones/{id}", s.handleRemovePhone)
}

// mayHandlePhones lets in only a client that manages accounts and may itself
// do all that a phone may.
func mayHandlePhones(w http.ResponseWriter, r *http.Request) bool {
	for _, capability := range append([]v1.Capability{v1.CapabilityAccountManage}, phoneCapabilities...) {
		if !RequireGrantCapability(w, r, capability) {
			return false
		}
	}
	return true
}

func (s *Server) handlePhoneCode(w http.ResponseWriter, r *http.Request) {
	if !mayHandlePhones(w, r) {
		return
	}
	code, err := s.phoneCodes.issue()
	if err != nil {
		writeError(w, GetRequestID(r.Context()), http.StatusInternalServerError, v1.CodeInternal, "Could not create a code", true)
		return
	}
	writeJSON(w, http.StatusOK, v1.Response[v1.PhoneCode]{Data: code, RequestID: GetRequestID(r.Context())})
}

// handlePhoneClaim runs before authentication: the code is the proof.
func (s *Server) handlePhoneClaim(w http.ResponseWriter, r *http.Request, reqID string) {
	if !s.phoneCodes.allow() {
		writeError(w, reqID, http.StatusTooManyRequests, v1.CodeRateLimited, "Too many attempts. Wait a minute and try again.", true)
		return
	}
	var claim v1.PhoneClaim
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPhoneClaimBytes))
	if err != nil || json.Unmarshal(data, &claim) != nil {
		writeError(w, reqID, http.StatusBadRequest, v1.CodeInvalidRequest, "Malformed request", false)
		return
	}
	if !s.phoneCodes.use(claim.Code) {
		writeError(w, reqID, http.StatusForbidden, v1.CodePairingFailed, "The code is wrong, used or too old. Make a new one.", false)
		return
	}
	grant, err := s.config.TokenStore.RegisterClient(phoneName(claim.DeviceName), phoneCapabilities)
	if err != nil {
		writeError(w, reqID, http.StatusInternalServerError, v1.CodeInternal, "Could not store the phone. Make a new code.", false)
		return
	}
	log := logging.WithComponent("automation")
	log.Warn().Str("client_id", grant.ClientID).Msg("A phone got access to Send Later")
	writeJSON(w, http.StatusOK, v1.Response[v1.PhoneGrant]{
		Data:      v1.PhoneGrant{ClientID: grant.ClientID, Token: grant.Token, Capabilities: grant.Capabilities},
		RequestID: reqID,
	})
}

func (s *Server) handlePhones(w http.ResponseWriter, r *http.Request) {
	if !mayHandlePhones(w, r) {
		return
	}
	phones, err := s.phones()
	if err != nil {
		writeError(w, GetRequestID(r.Context()), http.StatusInternalServerError, v1.CodeInternal, "Could not read the phones", true)
		return
	}
	writeJSON(w, http.StatusOK, v1.Response[v1.PhoneList]{Data: v1.PhoneList{Items: phones}, RequestID: GetRequestID(r.Context())})
}

func (s *Server) handleRemovePhone(w http.ResponseWriter, r *http.Request) {
	if !mayHandlePhones(w, r) {
		return
	}
	reqID, id := GetRequestID(r.Context()), r.PathValue("id")
	phones, err := s.phones()
	if err == nil {
		// Only a phone: this route must not end a computer's access.
		if !slices.ContainsFunc(phones, func(phone v1.Phone) bool { return phone.ID == id }) {
			writeError(w, reqID, http.StatusNotFound, v1.CodeNotFound, "No such phone", false)
			return
		}
		err = s.config.TokenStore.RevokeClient(id)
	}
	if err != nil && !errors.Is(err, ErrClientNotFound) {
		writeError(w, reqID, http.StatusInternalServerError, v1.CodeInternal, "Could not remove the phone", true)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// phones lists the clients that can schedule mail and do nothing else.
func (s *Server) phones() ([]v1.Phone, error) {
	grants, err := s.config.TokenStore.ListClients()
	if err != nil {
		return nil, err
	}
	phones := []v1.Phone{}
	for _, grant := range grants {
		other := func(capability v1.Capability) bool { return !slices.Contains(phoneCapabilities, capability) }
		if grant.Revoked || !slices.Contains(grant.Capabilities, v1.CapabilityScheduleWrite) || slices.ContainsFunc(grant.Capabilities, other) {
			continue
		}
		phones = append(phones, v1.Phone{ID: grant.ClientID, Name: grant.Name, CreatedAt: grant.CreatedAt})
	}
	slices.SortFunc(phones, func(a, b v1.Phone) int { return a.CreatedAt.Compare(b.CreatedAt) })
	return phones, nil
}

// phoneName makes the name a phone gives fit to show and to store.
func phoneName(name string) string {
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == utf8.RuneError || !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, name))
	for len(name) > maxClientNameLength {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	if name = strings.TrimSpace(name); name == "" {
		return "Phone"
	}
	return name
}
