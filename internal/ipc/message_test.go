package ipc

import (
	"testing"
)

func TestNewMessage(t *testing.T) {
	msg, err := NewMessage(TypePing, nil)
	if err != nil {
		t.Fatalf("NewMessage failed: %v", err)
	}
	if msg.ID == "" {
		t.Fatal("expected non-empty ID")
	}
	if msg.Type != TypePing {
		t.Fatalf("expected type %q, got %q", TypePing, msg.Type)
	}
	if msg.Payload != nil {
		t.Fatalf("expected nil payload, got %v", msg.Payload)
	}
}

func TestNewMessageWithPayload(t *testing.T) {
	payload := ComposerReadyPayload{DraftID: "d1", Error: "gone"}
	msg, err := NewMessage(TypeComposerReady, payload)
	if err != nil {
		t.Fatalf("NewMessage failed: %v", err)
	}
	if msg.Type != TypeComposerReady {
		t.Fatalf("expected type %q, got %q", TypeComposerReady, msg.Type)
	}
	if msg.Payload == nil {
		t.Fatal("expected non-nil payload")
	}

	var parsed ComposerReadyPayload
	if err := msg.ParsePayload(&parsed); err != nil {
		t.Fatalf("ParsePayload failed: %v", err)
	}
	if parsed.DraftID != "d1" {
		t.Fatalf("expected DraftID %q, got %q", "d1", parsed.DraftID)
	}
	if parsed.Error != "gone" {
		t.Fatalf("expected Error %q, got %q", "gone", parsed.Error)
	}
}

func TestNewReply(t *testing.T) {
	original, err := NewMessage(TypePing, nil)
	if err != nil {
		t.Fatalf("NewMessage failed: %v", err)
	}

	reply, err := NewReply(original, TypePong, nil)
	if err != nil {
		t.Fatalf("NewReply failed: %v", err)
	}
	if reply.ReplyTo != original.ID {
		t.Fatalf("expected ReplyTo %q, got %q", original.ID, reply.ReplyTo)
	}
	if reply.Type != TypePong {
		t.Fatalf("expected type %q, got %q", TypePong, reply.Type)
	}
}

func TestParsePayload(t *testing.T) {
	payload := ComposerReadyPayload{DraftID: "d123", Error: "gone"}
	msg, err := NewMessage(TypeComposerReady, payload)
	if err != nil {
		t.Fatalf("NewMessage failed: %v", err)
	}

	var parsed ComposerReadyPayload
	if err := msg.ParsePayload(&parsed); err != nil {
		t.Fatalf("ParsePayload failed: %v", err)
	}
	if parsed.DraftID != "d123" {
		t.Fatalf("expected DraftID %q, got %q", "d123", parsed.DraftID)
	}
	if parsed.Error != "gone" {
		t.Fatalf("expected Error %q, got %q", "gone", parsed.Error)
	}
}

func TestParsePayloadNil(t *testing.T) {
	msg, err := NewMessage(TypePing, nil)
	if err != nil {
		t.Fatalf("NewMessage failed: %v", err)
	}

	var parsed ComposerReadyPayload
	if err := msg.ParsePayload(&parsed); err != nil {
		t.Fatalf("expected nil error for nil payload, got: %v", err)
	}
}
