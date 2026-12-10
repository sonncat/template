package convert

import (
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/sonncat/template/internal/domain/trip"
	tripv1 "github.com/sonncat/template/internal/generated/trip/v1"
	"github.com/sonncat/template/internal/model"
)

// Trip преобразует модель поездки в protobuf
func Trip(value *model.Trip) *tripv1.Trip {
	if value == nil {
		return nil
	}

	result := &tripv1.Trip{
		Id:       value.ID.String(),
		UserId:   value.UserID.String(),
		DriverId: value.DriverID.String(),
		StartPoint: &tripv1.Coordinates{
			Latitude:  proto.Float64(value.StartLatitude),
			Longitude: proto.Float64(value.StartLongitude),
		},
		EndPoint: &tripv1.Coordinates{
			Latitude:  proto.Float64(value.EndLatitude),
			Longitude: proto.Float64(value.EndLongitude),
		},
		Price:     value.Price,
		Status:    tripStatus(value.Status),
		StartedAt: timestamp(value.StartedAt),
	}

	if value.FinishedAt != nil {
		result.FinishedAt = timestamp(*value.FinishedAt)
	}

	if value.LastPositionAt != nil {
		result.LastPositionAt = timestamp(*value.LastPositionAt)
	}

	return result
}

// Position преобразует модель координаты в protobuf
func Position(value *model.Position) *tripv1.Position {
	if value == nil {
		return nil
	}

	return &tripv1.Position{
		Id:     value.ID,
		TripId: value.TripID.String(),
		Coordinates: &tripv1.Coordinates{
			Latitude:  proto.Float64(value.Latitude),
			Longitude: proto.Float64(value.Longitude),
		},
		RecordedAt: timestamp(value.RecordedAt),
	}
}

func tripStatus(value string) tripv1.TripStatus {
	switch value {
	case trip.StatusActive:
		return tripv1.TripStatus_TRIP_STATUS_ACTIVE
	case trip.StatusCompleted:
		return tripv1.TripStatus_TRIP_STATUS_COMPLETED
	default:
		return tripv1.TripStatus_TRIP_STATUS_UNSPECIFIED
	}
}

func timestamp(value time.Time) *timestamppb.Timestamp {
	if value.IsZero() {
		return nil
	}

	return timestamppb.New(value)
}
