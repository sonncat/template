package create

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/sonncat/template/internal/domain"
	"github.com/sonncat/template/internal/domain/trip"
	tripv1 "github.com/sonncat/template/internal/generated/trip/v1"
	"github.com/sonncat/template/internal/model"
)

func TestHandleCreatesTrip(t *testing.T) {
	ctrl := gomock.NewController(t)
	usecase := NewMocktripUseCase(ctrl)

	userID := uuid.New()
	driverID := uuid.New()
	tripID := uuid.New()
	startedAt := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

	request := &tripv1.CreateTripRequest{
		UserId:     userID.String(),
		DriverId:   driverID.String(),
		StartPoint: &tripv1.Coordinates{Latitude: proto.Float64(59.9), Longitude: proto.Float64(30.3)},
		EndPoint:   &tripv1.Coordinates{Latitude: proto.Float64(60.0), Longitude: proto.Float64(30.4)},
		Price:      proto.Int64(1450),
	}

	expected := &model.Trip{
		UserID:         userID,
		DriverID:       driverID,
		StartLatitude:  59.9,
		StartLongitude: 30.3,
		EndLatitude:    60.0,
		EndLongitude:   30.4,
		Price:          1450,
	}

	created := &model.Trip{
		ID:             tripID,
		UserID:         userID,
		DriverID:       driverID,
		StartLatitude:  59.9,
		StartLongitude: 30.3,
		EndLatitude:    60.0,
		EndLongitude:   30.4,
		Price:          1450,
		Status:         trip.StatusActive,
		StartedAt:      startedAt,
	}

	usecase.EXPECT().
		Execute(gomock.Any(), gomock.Eq(expected)).
		Return(created, nil)

	response, err := New(usecase, time.Second).Handle(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}

	if response.Id != tripID.String() ||
		response.UserId != userID.String() ||
		response.DriverId != driverID.String() ||
		response.Price != 1450 ||
		response.Status != tripv1.TripStatus_TRIP_STATUS_ACTIVE {
		t.Errorf("unexpected response: %+v", response)
	}

	if response.StartedAt == nil || !response.StartedAt.AsTime().Equal(startedAt) {
		t.Errorf("unexpected started_at: %v", response.StartedAt)
	}
}

func TestHandleRejectsInvalidRequest(t *testing.T) {
	ctrl := gomock.NewController(t)
	usecase := NewMocktripUseCase(ctrl)

	request := &tripv1.CreateTripRequest{
		UserId:     "invalid",
		DriverId:   uuid.NewString(),
		StartPoint: &tripv1.Coordinates{Latitude: proto.Float64(0), Longitude: proto.Float64(0)},
		EndPoint:   &tripv1.Coordinates{Latitude: proto.Float64(0), Longitude: proto.Float64(0)},
	}

	response, err := New(usecase, time.Second).Handle(context.Background(), request)

	if response != nil {
		t.Errorf("response = %v, want nil", response)
	}

	if code := status.Code(err); code != codes.InvalidArgument {
		t.Errorf("status = %v, want %v", code, codes.InvalidArgument)
	}
}

func TestHandleMapsUseCaseErrors(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want codes.Code
	}{
		{
			name: "validation",
			err:  &domain.ValidationError{Field: "price", Message: "invalid"},
			want: codes.InvalidArgument,
		},
		{
			name: "driver busy",
			err:  domain.ErrDriverBusy,
			want: codes.AlreadyExists,
		},
		{
			name: "internal",
			err:  errors.New("database error"),
			want: codes.Internal,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			usecase := NewMocktripUseCase(ctrl)

			usecase.EXPECT().
				Execute(gomock.Any(), gomock.Any()).
				Return(nil, tt.err)

			request := &tripv1.CreateTripRequest{
				UserId:     uuid.NewString(),
				DriverId:   uuid.NewString(),
				StartPoint: &tripv1.Coordinates{Latitude: proto.Float64(0), Longitude: proto.Float64(0)},
				EndPoint:   &tripv1.Coordinates{Latitude: proto.Float64(0), Longitude: proto.Float64(0)},
				Price:      proto.Int64(0),
			}

			response, err := New(usecase, time.Second).Handle(context.Background(), request)

			if response != nil {
				t.Errorf("response = %v, want nil", response)
			}

			if code := status.Code(err); code != tt.want {
				t.Errorf("status = %v, want %v", code, tt.want)
			}
		})
	}
}
