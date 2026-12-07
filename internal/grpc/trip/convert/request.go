package convert

import (
	"fmt"

	"github.com/google/uuid"

	"github.com/sonncat/template/internal/domain"
	tripv1 "github.com/sonncat/template/internal/generated/trip/v1"
	"github.com/sonncat/template/internal/model"
)

const requiredMessage = "is required"

// UUID разбирает идентификатор из запроса
func UUID(value, field string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil {
		return uuid.Nil, &domain.ValidationError{
			Field:   field,
			Message: "must be a valid non-zero UUID",
		}
	}

	return id, nil
}

// CreateTripRequest преобразует запрос создания поездки в модель
func CreateTripRequest(request *tripv1.CreateTripRequest) (*model.Trip, error) {
	if request == nil {
		return nil, &domain.ValidationError{Field: "request", Message: requiredMessage}
	}

	userID, err := UUID(request.UserId, "user_id")
	if err != nil {
		return nil, err
	}

	driverID, err := UUID(request.DriverId, "driver_id")
	if err != nil {
		return nil, err
	}

	if request.StartPoint == nil {
		return nil, &domain.ValidationError{Field: "start_point", Message: requiredMessage}
	}

	if request.EndPoint == nil {
		return nil, &domain.ValidationError{Field: "end_point", Message: requiredMessage}
	}

	return &model.Trip{
		UserID:         userID,
		DriverID:       driverID,
		StartLatitude:  request.StartPoint.Latitude,
		StartLongitude: request.StartPoint.Longitude,
		EndLatitude:    request.EndPoint.Latitude,
		EndLongitude:   request.EndPoint.Longitude,
		Price:          request.Price,
	}, nil
}

// AddPositionRequest преобразует запрос сохранения координаты в модель
func AddPositionRequest(request *tripv1.AddPositionRequest) (*model.Position, error) {
	if request == nil {
		return nil, &domain.ValidationError{Field: "request", Message: requiredMessage}
	}

	tripID, err := UUID(request.TripId, "trip_id")
	if err != nil {
		return nil, err
	}

	if request.Coordinates == nil {
		return nil, &domain.ValidationError{Field: "coordinates", Message: requiredMessage}
	}

	if request.RecordedAt == nil {
		return nil, &domain.ValidationError{Field: "recorded_at", Message: requiredMessage}
	}

	if err := request.RecordedAt.CheckValid(); err != nil {
		return nil, &domain.ValidationError{
			Field:   "recorded_at",
			Message: fmt.Sprintf("invalid timestamp: %v", err),
		}
	}

	return &model.Position{
		TripID:     tripID,
		Latitude:   request.Coordinates.Latitude,
		Longitude:  request.Coordinates.Longitude,
		RecordedAt: request.RecordedAt.AsTime(),
	}, nil
}
