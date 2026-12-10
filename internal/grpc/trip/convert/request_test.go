package convert

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/sonncat/template/internal/domain"
	tripv1 "github.com/sonncat/template/internal/generated/trip/v1"
)

func TestUUID(t *testing.T) {
	id := uuid.New()

	got, err := UUID(id.String(), "trip_id")
	if err != nil || got != id {
		t.Fatalf("UUID() = %v, %v; want %v", got, err, id)
	}

	for _, value := range []string{"", "invalid", uuid.Nil.String()} {
		_, err := UUID(value, "trip_id")

		var validationErr *domain.ValidationError
		if !errors.As(err, &validationErr) {
			t.Errorf("UUID(%q) error = %v, want validation error", value, err)
		}
	}
}

func TestCreateTripRequest(t *testing.T) {
	userID := uuid.New()
	driverID := uuid.New()

	request := &tripv1.CreateTripRequest{
		UserId:     userID.String(),
		DriverId:   driverID.String(),
		StartPoint: &tripv1.Coordinates{Latitude: proto.Float64(0), Longitude: proto.Float64(0)},
		EndPoint:   &tripv1.Coordinates{Latitude: proto.Float64(59.9), Longitude: proto.Float64(30.3)},
		Price:      proto.Int64(1450),
	}

	got, err := CreateTripRequest(request)
	if err != nil {
		t.Fatal(err)
	}

	if got.UserID != userID || got.DriverID != driverID ||
		got.StartLatitude != 0 || got.StartLongitude != 0 ||
		got.EndLatitude != 59.9 || got.EndLongitude != 30.3 ||
		got.Price != 1450 {
		t.Errorf("unexpected trip: %+v", got)
	}

	request.StartPoint = nil
	if _, err := CreateTripRequest(request); err == nil {
		t.Error("missing start point must return an error")
	}

	if _, err := CreateTripRequest(nil); err == nil {
		t.Error("nil request must return an error")
	}
}

func TestAddPositionRequest(t *testing.T) {
	tripID := uuid.New()
	recordedAt := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

	request := &tripv1.AddPositionRequest{
		TripId:      tripID.String(),
		Coordinates: &tripv1.Coordinates{Latitude: proto.Float64(0), Longitude: proto.Float64(0)},
		RecordedAt:  timestamppb.New(recordedAt),
	}

	got, err := AddPositionRequest(request)
	if err != nil {
		t.Fatal(err)
	}

	if got.TripID != tripID || got.Latitude != 0 || got.Longitude != 0 ||
		!got.RecordedAt.Equal(recordedAt) {
		t.Errorf("unexpected position: %+v", got)
	}

	request.RecordedAt = &timestamppb.Timestamp{Nanos: 1_000_000_000}
	if _, err := AddPositionRequest(request); err == nil {
		t.Error("invalid timestamp must return an error")
	}

	request.RecordedAt = nil
	if _, err := AddPositionRequest(request); err == nil {
		t.Error("missing timestamp must return an error")
	}

	if _, err := AddPositionRequest(nil); err == nil {
		t.Error("nil request must return an error")
	}
}
