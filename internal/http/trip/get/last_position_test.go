package get

import (
	"testing"
	"time"

	"github.com/sonncat/template/internal/model"
)

func TestToAPITripLastPositionAt(t *testing.T) {
	last := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	got := toAPITrip(&model.Trip{LastPositionAt: &last})
	if got.LastPositionAt == nil || !got.LastPositionAt.Equal(last) {
		t.Fatalf("last_position_at = %v, want %v", got.LastPositionAt, last)
	}
	got = toAPITrip(&model.Trip{})
	if got.LastPositionAt != nil {
		t.Fatalf("last_position_at = %v, want nil", got.LastPositionAt)
	}
}
