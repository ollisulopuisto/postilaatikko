package ipc

import (
	"encoding/json"

	"github.com/google/uuid"
)

// Message type constants for Composer -> Main communication
const (
	// TypeComposerReady indicates the composer finished loading
	TypeComposerReady = "composer_ready"

	// TypeComposerClosed indicates the composer window was closed
	TypeComposerClosed = "composer_closed"
)

// Message type constants for Main -> Composer (broadcast) communication
const (
	// TypePasteRequested asks focused composer windows to read their own clipboard.
	TypePasteRequested = "paste_requested"

	// TypeUndoRequested asks the focused composer to undo its local draft edit.
	TypeUndoRequested = "undo_requested"

	// TypeThemeChanged indicates the system theme changed
	TypeThemeChanged = "theme_changed"

	// TypeShutdown indicates the main app is closing
	TypeShutdown = "shutdown"
)

// Bidirectional message type constants
const (
	// TypePing is a health check request
	TypePing = "ping"

	// TypePong is a health check response
	TypePong = "pong"

	// TypeAuth is the authentication message (first message from client)
	TypeAuth = "auth"

	// TypeAuthResponse is the server's response to authentication
	TypeAuthResponse = "auth_response"

	// TypeError indicates an error occurred
	TypeError = "error"
)

// ComposerReadyPayload is the payload for TypeComposerReady messages. DraftID
// is the draft the window was opened with; Error says why it did not load.
type ComposerReadyPayload struct {
	DraftID string `json:"draft_id,omitempty"`
	Error   string `json:"error,omitempty"`
}

// ComposerClosedPayload is the payload for TypeComposerClosed messages.
type ComposerClosedPayload struct {
	DraftID *int64 `json:"draft_id,omitempty"`
}

// ThemeChangedPayload is the payload for TypeThemeChanged messages.
type ThemeChangedPayload struct {
	Theme string `json:"theme"` // "light", "dark", or "system"
}

// ShutdownPayload is the payload for TypeShutdown messages.
type ShutdownPayload struct {
	Reason string `json:"reason,omitempty"`
}

// AuthPayload is the payload for TypeAuth messages.
type AuthPayload struct {
	Token string `json:"token"`
}

// AuthResponsePayload is the payload for TypeAuthResponse messages.
type AuthResponsePayload struct {
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
}

// NewMessage creates a new message with a unique ID.
func NewMessage(msgType string, payload interface{}) (Message, error) {
	msg := Message{
		ID:   uuid.New().String(),
		Type: msgType,
	}

	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return Message{}, err
		}
		msg.Payload = data
	}

	return msg, nil
}

// NewReply creates a reply to an existing message.
func NewReply(original Message, msgType string, payload interface{}) (Message, error) {
	msg, err := NewMessage(msgType, payload)
	if err != nil {
		return Message{}, err
	}
	msg.ReplyTo = original.ID
	return msg, nil
}

// ParsePayload unmarshals the message payload into the provided struct.
func (m *Message) ParsePayload(v interface{}) error {
	if m.Payload == nil {
		return nil
	}
	return json.Unmarshal(m.Payload, v)
}
