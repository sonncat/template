package convert

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/sonncat/template/internal/domain/trip"
	tripv1 "github.com/sonncat/template/internal/generated/trip/v1"
	"github.com/sonncat/template/internal/model"
)

func TestTrip(t *testing.T) {
	if Trip(nil) != nil {
		t.Fatal("Trip(nil) must return nil")
	}

	id := uuid.New()
	userID := uuid.New()
	driverID := uuid.New()
	startedAt := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	finishedAt := startedAt.Add(time.Hour)
	lastPositionAt := startedAt.Add(30 * time.Minute)

	got := Trip(&model.Trip{
		ID:             id,
		UserID:         userID,
		DriverID:       driverID,
		StartLatitude:  59.9,
		StartLongitude: 30.3,
		EndLatitude:    60.0,
		EndLongitude:   30.4,
		Price:          1450,
		Status:         trip.StatusCompleted,
		StartedAt:      startedAt,
		FinishedAt:     &finishedAt,
		LastPositionAt: &lastPositionAt,
	})

	if got.Id != id.String() || got.UserId != userID.String() || got.DriverId != driverID.String() {
		t.Errorf("unexpected IDs: %+v", got)
	}

	if got.StartPoint.GetLatitude() != 59.9 || got.StartPoint.GetLongitude() != 30.3 {
		t.Errorf("unexpected start point: %+v", got.StartPoint)
	}

	if got.EndPoint.GetLatitude() != 60.0 || got.EndPoint.GetLongitude() != 30.4 {
		t.Errorf("unexpected end point: %+v", got.EndPoint)
	}

	if got.Price != 1450 || got.Status != tripv1.TripStatus_TRIP_STATUS_COMPLETED {
		t.Errorf("unexpected price or status: %+v", got)
	}

	if got.StartedAt == nil || !got.StartedAt.AsTime().Equal(startedAt) {
		t.Errorf("unexpected started_at: %v", got.StartedAt)
	}

	if got.FinishedAt == nil || !got.FinishedAt.AsTime().Equal(finishedAt) {
		t.Errorf("unexpected finished_at: %v", got.FinishedAt)
	}

	if got.LastPositionAt == nil || !got.LastPositionAt.AsTime().Equal(lastPositionAt) {
		t.Errorf("unexpected last_position_at: %v", got.LastPositionAt)
	}
}

func TestTripZeroTimesAndStatus(t *testing.T) {
	got := Trip(&model.Trip{})

	if got.StartedAt != nil || got.FinishedAt != nil || got.LastPositionAt != nil {
		t.Errorf("zero times must be absent: %+v", got)
	}

	if got.Status != tripv1.TripStatus_TRIP_STATUS_UNSPECIFIED {
		t.Errorf("status = %v, want unspecified", got.Status)
	}

	got = Trip(&model.Trip{Status: trip.StatusActive})
	if got.Status != tripv1.TripStatus_TRIP_STATUS_ACTIVE {
		t.Errorf("status = %v, want active", got.Status)
	}
}

func TestPosition(t *testing.T) {
	if Position(nil) != nil {
		t.Fatal("Position(nil) must return nil")
	}

	tripID := uuid.New()
	recordedAt := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

	got := Position(&model.Position{
		ID:         42,
		TripID:     tripID,
		Latitude:   59.9,
		Longitude:  30.3,
		RecordedAt: recordedAt,
	})

	if got.Id != 42 || got.TripId != tripID.String() {
		t.Errorf("unexpected IDs: %+v", got)
	}

	if got.Coordinates.GetLatitude() != 59.9 || got.Coordinates.GetLongitude() != 30.3 {
		t.Errorf("unexpected coordinates: %+v", got.Coordinates)
	}

	if got.RecordedAt == nil || !got.RecordedAt.AsTime().Equal(recordedAt) {
		t.Errorf("unexpected recorded_at: %v", got.RecordedAt)
	}

	if got := Position(&model.Position{}); got.RecordedAt != nil {
		t.Errorf("zero recorded_at must be absent: %v", got.RecordedAt)
	}
}
