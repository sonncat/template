package convert

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/sonncat/template/internal/domain"
	tripv1 "github.com/sonncat/template/internal/generated/trip/v1"
)

func TestCreateTripRequestRequiresNumericFields(t *testing.T) {
	for _, test := range []struct {
		name   string
		field  string
		remove func(*tripv1.CreateTripRequest)
	}{
		{"price", "price", func(r *tripv1.CreateTripRequest) { r.Price = nil }},
		{"start latitude", "start_point.latitude", func(r *tripv1.CreateTripRequest) { r.StartPoint.Latitude = nil }},
		{"start longitude", "start_point.longitude", func(r *tripv1.CreateTripRequest) { r.StartPoint.Longitude = nil }},
		{"end latitude", "end_point.latitude", func(r *tripv1.CreateTripRequest) { r.EndPoint.Latitude = nil }},
		{"end longitude", "end_point.longitude", func(r *tripv1.CreateTripRequest) { r.EndPoint.Longitude = nil }},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := &tripv1.CreateTripRequest{
				UserId: uuid.NewString(), DriverId: uuid.NewString(), Price: proto.Int64(0),
				StartPoint: &tripv1.Coordinates{Latitude: proto.Float64(0), Longitude: proto.Float64(0)},
				EndPoint:   &tripv1.Coordinates{Latitude: proto.Float64(0), Longitude: proto.Float64(0)},
			}
			test.remove(r)
			var invalid *domain.ValidationError
			if _, err := CreateTripRequest(r); !errors.As(err, &invalid) || invalid.Field != test.field {
				t.Fatalf("error = %v, want validation error for %s", err, test.field)
			}
		})
	}
}

func TestExplicitZeroSurvivesProtoSerialization(t *testing.T) {
	original := &tripv1.CreateTripRequest{
		UserId: uuid.NewString(), DriverId: uuid.NewString(), Price: proto.Int64(0),
		StartPoint: &tripv1.Coordinates{Latitude: proto.Float64(0), Longitude: proto.Float64(0)},
		EndPoint:   &tripv1.Coordinates{Latitude: proto.Float64(0), Longitude: proto.Float64(0)},
	}
	encoded, err := proto.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	var decoded tripv1.CreateTripRequest
	if err := proto.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	trip, err := CreateTripRequest(&decoded)
	if err != nil || trip.Price != 0 || trip.StartLatitude != 0 || trip.StartLongitude != 0 {
		t.Fatalf("trip = %v, error = %v", trip, err)
	}
}

func TestAddPositionRequiresBothCoordinates(t *testing.T) {
	for _, test := range []struct {
		name        string
		coordinates *tripv1.Coordinates
	}{
		{"missing latitude", &tripv1.Coordinates{Longitude: proto.Float64(0)}},
		{"missing longitude", &tripv1.Coordinates{Latitude: proto.Float64(0)}},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := &tripv1.AddPositionRequest{TripId: uuid.NewString(), Coordinates: test.coordinates, RecordedAt: timestamppb.Now()}
			var invalid *domain.ValidationError
			if _, err := AddPositionRequest(r); !errors.As(err, &invalid) {
				t.Fatalf("error = %v, want validation error", err)
			}
		})
	}
}
