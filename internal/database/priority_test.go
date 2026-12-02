package database

import (
	"context"
	"testing"
	"time"
)

// Background sync yields to user actions: while a foreground write is in
// flight, YieldToForeground waits (bounded) instead of competing for the
// single SQLite write lock.
func TestYieldToForegroundWaitsWhileForegroundActive(t *testing.T) {
	done := BeginForeground()
	start := time.Now()
	go func() {
		time.Sleep(60 * time.Millisecond)
		done()
	}()
	YieldToForeground(context.Background(), time.Second)
	if waited := time.Since(start); waited < 50*time.Millisecond {
		t.Fatalf("background did not wait for the foreground write (%v)", waited)
	}
	// Idle: returns at once.
	start = time.Now()
	YieldToForeground(context.Background(), time.Second)
	if waited := time.Since(start); waited > 10*time.Millisecond {
		t.Fatalf("idle yield waited %v", waited)
	}
}

func TestYieldToForegroundIsBounded(t *testing.T) {
	done := BeginForeground()
	defer done()
	start := time.Now()
	YieldToForeground(context.Background(), 40*time.Millisecond)
	if waited := time.Since(start); waited > 200*time.Millisecond {
		t.Fatalf("yield exceeded its bound: %v", waited)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start = time.Now()
	YieldToForeground(ctx, time.Second)
	if waited := time.Since(start); waited > 20*time.Millisecond {
		t.Fatalf("cancelled yield waited %v", waited)
	}
}

func TestBeginForegroundDoneIsIdempotent(t *testing.T) {
	done := BeginForeground()
	done()
	done()
	start := time.Now()
	YieldToForeground(context.Background(), time.Second)
	if time.Since(start) > 10*time.Millisecond {
		t.Fatal("double done left the gate held")
	}
}
