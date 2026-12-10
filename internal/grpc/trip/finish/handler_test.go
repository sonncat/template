package finish

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/sonncat/template/internal/domain"
	"github.com/sonncat/template/internal/domain/trip"
	tripv1 "github.com/sonncat/template/internal/generated/trip/v1"
	"github.com/sonncat/template/internal/model"
)

func TestHandleFinishesTrip(t *testing.T) {
	ctrl := gomock.NewController(t)
	usecase := NewMocktripUseCase(ctrl)
	id := uuid.New()
	finishedAt := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

	usecase.EXPECT().
		Execute(gomock.Any(), id).
		Return(&model.Trip{
			ID:         id,
			Status:     trip.StatusCompleted,
			FinishedAt: &finishedAt,
		}, nil)

	response, err := New(usecase).Handle(
		context.Background(),
		&tripv1.FinishTripRequest{TripId: id.String()},
	)
	if err != nil {
		t.Fatal(err)
	}

	if response.Id != id.String() || response.Status != tripv1.TripStatus_TRIP_STATUS_COMPLETED {
		t.Errorf("unexpected response: %+v", response)
	}

	if response.FinishedAt == nil || !response.FinishedAt.AsTime().Equal(finishedAt) {
		t.Errorf("unexpected finished_at: %v", response.FinishedAt)
	}
}

func TestHandleRejectsInvalidID(t *testing.T) {
	ctrl := gomock.NewController(t)
	usecase := NewMocktripUseCase(ctrl)

	response, err := New(usecase).Handle(
		context.Background(),
		&tripv1.FinishTripRequest{TripId: "invalid"},
	)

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
			usecase := NewMocktripUseCase(ctrl)
			id := uuid.New()

			usecase.EXPECT().
				Execute(gomock.Any(), id).
				Return(nil, tt.err)

			response, err := New(usecase).Handle(
				context.Background(),
				&tripv1.FinishTripRequest{TripId: id.String()},
			)

			if response != nil || status.Code(err) != tt.want {
				t.Errorf("response = %v, error = %v; want %v", response, err, tt.want)
			}
		})
	}
}
