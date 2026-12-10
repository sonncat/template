package addposition

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/sonncat/template/internal/domain"
	tripv1 "github.com/sonncat/template/internal/generated/trip/v1"
	"github.com/sonncat/template/internal/model"
)

func TestHandleSavesPosition(t *testing.T) {
	ctrl := gomock.NewController(t)
	usecase := NewMockpositionUseCase(ctrl)
	canceller := NewMocktaskCanceller(ctrl)
	metrics := NewMockpositionSavedMetric(ctrl)

	tripID := uuid.New()
	recordedAt := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

	request := &tripv1.AddPositionRequest{
		TripId:      tripID.String(),
		Coordinates: &tripv1.Coordinates{Latitude: proto.Float64(59.9), Longitude: proto.Float64(30.3)},
		RecordedAt:  timestamppb.New(recordedAt),
	}

	expected := &model.Position{
		TripID:     tripID,
		Latitude:   59.9,
		Longitude:  30.3,
		RecordedAt: recordedAt,
	}

	saved := &model.Position{
		ID:         42,
		TripID:     tripID,
		Latitude:   59.9,
		Longitude:  30.3,
		RecordedAt: recordedAt,
	}

	gomock.InOrder(
		usecase.EXPECT().
			Execute(gomock.Any(), gomock.Eq(expected)).
			Return(saved, nil),
		canceller.EXPECT().Cancel(tripID),
		metrics.EXPECT().PositionSaved(gomock.Any()),
	)

	response, err := New(usecase, canceller, metrics, time.Second).
		Handle(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}

	if response.Id != 42 || response.TripId != tripID.String() {
		t.Errorf("unexpected response: %+v", response)
	}

	if response.Coordinates.GetLatitude() != 59.9 ||
		response.Coordinates.GetLongitude() != 30.3 {
		t.Errorf("unexpected coordinates: %+v", response.Coordinates)
	}

	if response.RecordedAt == nil || !response.RecordedAt.AsTime().Equal(recordedAt) {
		t.Errorf("unexpected recorded_at: %v", response.RecordedAt)
	}
}

func TestHandleRejectsInvalidRequest(t *testing.T) {
	ctrl := gomock.NewController(t)
	usecase := NewMockpositionUseCase(ctrl)
	canceller := NewMocktaskCanceller(ctrl)
	metrics := NewMockpositionSavedMetric(ctrl)

	request := &tripv1.AddPositionRequest{
		TripId:      "invalid",
		Coordinates: &tripv1.Coordinates{Latitude: proto.Float64(0), Longitude: proto.Float64(0)},
		RecordedAt:  timestamppb.Now(),
	}

	response, err := New(usecase, canceller, metrics, time.Second).
		Handle(context.Background(), request)

	if response != nil || status.Code(err) != codes.InvalidArgument {
		t.Errorf("response = %v, error = %v; want InvalidArgument", response, err)
	}
}

func TestHandleMapsUseCaseErrors(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want codes.Code
	}{
		{
			name: "trip not found",
			err:  domain.ErrTripNotFound,
			want: codes.NotFound,
		},
		{
			name: "trip completed",
			err:  domain.ErrTripCompleted,
			want: codes.FailedPrecondition,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			usecase := NewMockpositionUseCase(ctrl)
			canceller := NewMocktaskCanceller(ctrl)
			metrics := NewMockpositionSavedMetric(ctrl)

			usecase.EXPECT().
				Execute(gomock.Any(), gomock.Any()).
				Return(nil, tt.err)

			request := &tripv1.AddPositionRequest{
				TripId:      uuid.NewString(),
				Coordinates: &tripv1.Coordinates{Latitude: proto.Float64(0), Longitude: proto.Float64(0)},
				RecordedAt:  timestamppb.Now(),
			}

			response, err := New(usecase, canceller, metrics, time.Second).
				Handle(context.Background(), request)

			if response != nil || status.Code(err) != tt.want {
				t.Errorf("response = %v, error = %v; want %v", response, err, tt.want)
			}
		})
	}
}
