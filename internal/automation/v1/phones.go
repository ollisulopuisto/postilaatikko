package v1

import "time"

// PhoneClaimPath is where a phone exchanges a one-time code for its token. It
// needs no token, and exists only while a code can be used.
const PhoneClaimPath = "/v1/pairing/phone"

// PhoneCode is a one-time code for one phone.
type PhoneCode struct {
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// PhoneClaim is what a phone sends. DeviceName is only shown to the owner.
type PhoneClaim struct {
	Code       string `json:"code"`
	DeviceName string `json:"deviceName"`
}

// PhoneGrant is a phone's access. The token is shown only here.
type PhoneGrant struct {
	ClientID     string       `json:"clientId"`
	Token        string       `json:"token"`
	Capabilities []Capability `json:"capabilities"`
}

// Phone is a client that can schedule mail and do nothing else.
type Phone struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
}

// PhoneList holds the phones that have access now.
type PhoneList struct {
	Items []Phone `json:"items"`
}
