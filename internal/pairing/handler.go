package pairing

import (
	"crypto/hmac"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ollisulopuisto/postilaatikko/internal/logging"
)

const (
	maxClaimBody    = 4 << 10
	claimsPerMinute = 10
)

// GrantIssuer creates the device grant for a successful claim.
type GrantIssuer func(deviceName string) (clientID, token string, capabilities []string, err error)

// Handler serves the claim route. Mount it only while Live reports true; the
// automation server falls through to its normal authenticated routing
// otherwise, so the route is indistinguishable from an unknown one.
type Handler struct {
	store *Store
	issue GrantIssuer
	now   func() time.Time

	mu      sync.Mutex // serializes claims: one code, one grant
	window  time.Time
	inSlice int
}

// NewHandler returns a claim handler.
func NewHandler(store *Store, issue GrantIssuer) *Handler {
	return &Handler{store: store, issue: issue, now: time.Now}
}

// Live reports whether a code can currently be claimed.
func (h *Handler) Live() bool { return h.store.Live() }

func (h *Handler) allow() bool {
	now := h.now()
	if now.Sub(h.window) >= time.Minute {
		h.window, h.inSlice = now, 0
	}
	h.inSlice++
	return h.inSlice <= claimsPerMinute
}

func writeClaimJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

type claimError struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func fail(w http.ResponseWriter) {
	var body claimError
	body.Error.Code = "pairing_failed"
	body.Error.Message = "Pairing failed. Create a new code on the helper and try again."
	writeClaimJSON(w, http.StatusForbidden, body)
}

func decodeFixed(value string, size int) ([]byte, bool) {
	raw, err := hex.DecodeString(value)
	return raw, err == nil && len(raw) == size
}

// ServeHTTP verifies a claim and issues one grant per code.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.allow() {
		var body claimError
		body.Error.Code = "rate_limited"
		body.Error.Message = "Too many pairing attempts. Wait a minute and try again."
		writeClaimJSON(w, http.StatusTooManyRequests, body)
		return
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, maxClaimBody+1))
	if err != nil || len(data) > maxClaimBody {
		fail(w)
		return
	}
	var request ClaimRequest
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil || request.Version != Version ||
		!utf8.ValidString(request.DeviceName) || len([]rune(request.DeviceName)) > MaxDeviceNameLen {
		fail(w)
		return
	}
	lookupRaw, okLookup := decodeFixed(request.Lookup, LookupSize)
	nonce, okNonce := decodeFixed(request.DeviceNonce, 16)
	proof, okProof := decodeFixed(request.Proof, 32)
	if !okLookup || !okNonce || !okProof {
		fail(w)
		return
	}
	var lookup [LookupSize]byte
	copy(lookup[:], lookupRaw)

	// 1-2. A live code with this lookup and fewer than MaxFailures failures.
	// An unknown lookup touches no code, so it cannot burn the failure count.
	pending, secret, ok := h.store.load()
	if !ok || !hmac.Equal([]byte(pending.Lookup), []byte(hex.EncodeToString(lookup[:]))) {
		fail(w)
		return
	}
	// 3. TLS 1.3 with an exporter value.
	if r.TLS == nil {
		fail(w)
		return
	}
	ekm, err := ChannelBinding(*r.TLS, lookup)
	if err != nil {
		fail(w)
		return
	}
	// 4. Proof in constant time.
	if !hmac.Equal(proof, ClaimProof(secret, ekm, lookup, nonce, request.DeviceName)) {
		h.store.recordFailure(pending)
		fail(w)
		return
	}
	// Consume before issuing: a code yields at most one grant even if issuing fails.
	if err := h.store.consume(); err != nil {
		fail(w)
		return
	}
	deviceName := strings.TrimSpace(request.DeviceName)
	if deviceName == "" {
		deviceName = "Paired desktop"
	}
	clientID, token, capabilities, err := h.issue(deviceName)
	if err != nil {
		log := logging.WithComponent("pairing")
		log.Error().Err(err).Msg("Pairing code consumed but the device grant could not be created")
		fail(w)
		return
	}
	pairedAt := h.now().UTC()
	h.store.recordResult(Result{Lookup: pending.Lookup, DeviceName: deviceName, ClientID: clientID, PairedAt: pairedAt})
	log := logging.WithComponent("pairing")
	log.Warn().Str("client_id", clientID).Str("device", deviceName).Time("paired_at", pairedAt).Msg("Paired a new desktop")
	writeClaimJSON(w, http.StatusOK, ClaimResponse{
		ClientID: clientID, Token: token, Capabilities: capabilities,
		Confirm: hex.EncodeToString(ConfirmMAC(secret, ekm, lookup, nonce, clientID, token)),
	})
}
