package get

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

func TestHandleGetsTrip(t *testing.T) {
	ctrl := gomock.NewController(t)
	usecase := NewMocktripUseCase(ctrl)
	id := uuid.New()

	usecase.EXPECT().
		Execute(gomock.Any(), id).
		Return(&model.Trip{ID: id, Status: trip.StatusActive}, nil)

	response, err := New(usecase, time.Second).Handle(
		context.Background(),
		&tripv1.GetTripRequest{TripId: id.String()},
	)
	if err != nil {
		t.Fatal(err)
	}

	if response.Id != id.String() || response.Status != tripv1.TripStatus_TRIP_STATUS_ACTIVE {
		t.Errorf("unexpected response: %+v", response)
	}
}

func TestHandleRejectsInvalidID(t *testing.T) {
	ctrl := gomock.NewController(t)
	usecase := NewMocktripUseCase(ctrl)

	response, err := New(usecase, time.Second).Handle(
		context.Background(),
		&tripv1.GetTripRequest{TripId: "invalid"},
	)

	if response != nil || status.Code(err) != codes.InvalidArgument {
		t.Errorf("response = %v, error = %v; want InvalidArgument", response, err)
	}
}

func TestHandleTripNotFound(t *testing.T) {
	ctrl := gomock.NewController(t)
	usecase := NewMocktripUseCase(ctrl)
	id := uuid.New()

	usecase.EXPECT().
		Execute(gomock.Any(), id).
		Return(nil, domain.ErrTripNotFound)

	response, err := New(usecase, time.Second).Handle(
		context.Background(),
		&tripv1.GetTripRequest{TripId: id.String()},
	)

	if response != nil || status.Code(err) != codes.NotFound {
		t.Errorf("response = %v, error = %v; want NotFound", response, err)
	}
}
