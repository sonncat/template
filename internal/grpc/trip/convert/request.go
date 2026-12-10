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

	if err := validateCoordinates(request.StartPoint, "start_point"); err != nil {
		return nil, err
	}
	if err := validateCoordinates(request.EndPoint, "end_point"); err != nil {
		return nil, err
	}
	if request.Price == nil {
		return nil, &domain.ValidationError{Field: "price", Message: requiredMessage}
	}

	return &model.Trip{
		UserID:         userID,
		DriverID:       driverID,
		StartLatitude:  request.StartPoint.GetLatitude(),
		StartLongitude: request.StartPoint.GetLongitude(),
		EndLatitude:    request.EndPoint.GetLatitude(),
		EndLongitude:   request.EndPoint.GetLongitude(),
		Price:          request.GetPrice(),
	}, nil
}

func validateCoordinates(value *tripv1.Coordinates, field string) error {
	if value == nil {
		return &domain.ValidationError{Field: field, Message: requiredMessage}
	}
	if value.Latitude == nil {
		return &domain.ValidationError{Field: field + ".latitude", Message: requiredMessage}
	}
	if value.Longitude == nil {
		return &domain.ValidationError{Field: field + ".longitude", Message: requiredMessage}
	}
	return nil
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

	if err := validateCoordinates(request.Coordinates, "coordinates"); err != nil {
		return nil, err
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
		Latitude:   request.Coordinates.GetLatitude(),
		Longitude:  request.Coordinates.GetLongitude(),
		RecordedAt: request.RecordedAt.AsTime(),
	}, nil
}
