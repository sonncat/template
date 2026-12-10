package tripcommands

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"

	"github.com/sonncat/template/internal/model"
)

type point struct {
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
}

type createTripCommand struct {
	CommandID  string     `json:"command_id"`
	UserID     string     `json:"user_id"`
	DriverID   string     `json:"driver_id"`
	StartPoint *point     `json:"start_point"`
	EndPoint   *point     `json:"end_point"`
	Price      *int64     `json:"price"`
	IssuedAt   *time.Time `json:"issued_at"`
}

func parseID(value, field string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil {
		return uuid.Nil, fmt.Errorf("%s must be a non-zero UUID", field)
	}
	return id, nil
}

// DecodeCommand разбирает команду, сохраняя совместимость с новыми полями
func DecodeCommand(data []byte) (uuid.UUID, *model.Trip, error) {
	var command createTripCommand
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&command); err != nil {
		return uuid.Nil, nil, fmt.Errorf("decode command: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return uuid.Nil, nil, fmt.Errorf("command must contain one JSON object")
	}
	commandID, err := parseID(command.CommandID, "command_id")
	if err != nil {
		return uuid.Nil, nil, err
	}
	userID, err := parseID(command.UserID, "user_id")
	if err != nil {
		return uuid.Nil, nil, err
	}
	driverID, err := parseID(command.DriverID, "driver_id")
	if err != nil {
		return uuid.Nil, nil, err
	}
	if command.StartPoint == nil || command.StartPoint.Latitude == nil || command.StartPoint.Longitude == nil {
		return uuid.Nil, nil, fmt.Errorf("start_point coordinates are required")
	}
	if command.EndPoint == nil || command.EndPoint.Latitude == nil || command.EndPoint.Longitude == nil {
		return uuid.Nil, nil, fmt.Errorf("end_point coordinates are required")
	}
	if command.Price == nil {
		return uuid.Nil, nil, fmt.Errorf("price is required")
	}
	if command.IssuedAt == nil || command.IssuedAt.IsZero() {
		return uuid.Nil, nil, fmt.Errorf("issued_at is required")
	}
	trip := &model.Trip{
		UserID: userID, DriverID: driverID, Price: *command.Price,
		StartLatitude: *command.StartPoint.Latitude, StartLongitude: *command.StartPoint.Longitude,
		EndLatitude: *command.EndPoint.Latitude, EndLongitude: *command.EndPoint.Longitude,
	}
	if err := trip.Validate(); err != nil {
		return uuid.Nil, nil, fmt.Errorf("validate trip: %w", err)
	}
	return commandID, trip, nil
}
