package positions

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestRequestCooldown(t *testing.T) {
	now := time.Date(2026, time.November, 29, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time {
		return now
	}

	cooldown := newRequestCooldown(30*time.Second, clock)

	first := uuid.New()
	second := uuid.New()

	if !cooldown.ready(first) {
		t.Fatal("new trip should be ready")
	}

	cooldown.mark(first)

	if cooldown.ready(first) {
		t.Error("trip should not be ready immediately after request")
	}
	if !cooldown.ready(second) {
		t.Error("another trip should not be blocked")
	}

	now = now.Add(30*time.Second - time.Nanosecond)

	if cooldown.ready(first) {
		t.Error("trip should not be ready before the interval ends")
	}

	now = now.Add(time.Nanosecond)

	if !cooldown.ready(first) {
		t.Error("trip should be ready when the interval ends")
	}

	cooldown.prune()

	cooldown.mu.Lock()
	remaining := len(cooldown.until)
	cooldown.mu.Unlock()

	if remaining != 0 {
		t.Errorf("remaining cooldown entries = %d, want 0", remaining)
	}
}
