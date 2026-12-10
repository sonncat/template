package listpositions

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/sonncat/template/internal/domain"
	tripv1 "github.com/sonncat/template/internal/generated/trip/v1"
	"github.com/sonncat/template/internal/model"
)

func TestHandleListsPositions(t *testing.T) {
	ctrl := gomock.NewController(t)
	usecase := NewMockpositionUseCase(ctrl)

	tripID := uuid.New()
	base := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

	positions := []model.Position{
		{ID: 1, TripID: tripID, RecordedAt: base},
		{ID: 2, TripID: tripID, RecordedAt: base.Add(time.Minute)},
		{ID: 3, TripID: tripID, RecordedAt: base.Add(2 * time.Minute)},
		{ID: 4, TripID: tripID, RecordedAt: base.Add(3 * time.Minute)},
	}

	usecase.EXPECT().
		Execute(gomock.Any(), tripID).
		Return(positions, nil)

	request := &tripv1.ListPositionsRequest{
		TripId: tripID.String(),
		From:   timestamppb.New(base.Add(time.Minute)),
		To:     timestamppb.New(base.Add(2 * time.Minute)),
		Limit:  1,
	}

	response, err := New(usecase, time.Second).Handle(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}

	if len(response.Positions) != 1 || response.Positions[0].Id != 2 {
		t.Errorf("positions = %+v, want position 2", response.Positions)
	}
}

func TestHandleIncludesRangeBoundaries(t *testing.T) {
	ctrl := gomock.NewController(t)
	usecase := NewMockpositionUseCase(ctrl)

	tripID := uuid.New()
	base := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	end := base.Add(time.Minute)

	usecase.EXPECT().
		Execute(gomock.Any(), tripID).
		Return([]model.Position{
			{ID: 1, TripID: tripID, RecordedAt: base},
			{ID: 2, TripID: tripID, RecordedAt: end},
		}, nil)

	request := &tripv1.ListPositionsRequest{
		TripId: tripID.String(),
		From:   timestamppb.New(base),
		To:     timestamppb.New(end),
	}

	response, err := New(usecase, time.Second).Handle(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}

	if len(response.Positions) != 2 {
		t.Errorf("positions count = %d, want 2", len(response.Positions))
	}
}

func TestHandleRejectsInvalidRequest(t *testing.T) {
	base := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		request *tripv1.ListPositionsRequest
	}{
		{
			name:    "nil request",
			request: nil,
		},
		{
			name: "invalid ID",
			request: &tripv1.ListPositionsRequest{
				TripId: "invalid",
			},
		},
		{
			name: "negative limit",
			request: &tripv1.ListPositionsRequest{
				TripId: uuid.NewString(),
				Limit:  -1,
			},
		},
		{
			name: "invalid timestamp",
			request: &tripv1.ListPositionsRequest{
				TripId: uuid.NewString(),
				From:   &timestamppb.Timestamp{Nanos: 1_000_000_000},
			},
		},
		{
			name: "from after to",
			request: &tripv1.ListPositionsRequest{
				TripId: uuid.NewString(),
				From:   timestamppb.New(base.Add(time.Minute)),
				To:     timestamppb.New(base),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			usecase := NewMockpositionUseCase(ctrl)

			response, err := New(usecase, time.Second).Handle(
				context.Background(),
				tt.request,
			)

			if response != nil || status.Code(err) != codes.InvalidArgument {
				t.Errorf("response = %v, error = %v; want InvalidArgument", response, err)
			}
		})
	}
}

func TestHandleTripNotFound(t *testing.T) {
	ctrl := gomock.NewController(t)
	usecase := NewMockpositionUseCase(ctrl)
	tripID := uuid.New()

	usecase.EXPECT().
		Execute(gomock.Any(), tripID).
		Return(nil, domain.ErrTripNotFound)

	response, err := New(usecase, time.Second).Handle(
		context.Background(),
		&tripv1.ListPositionsRequest{TripId: tripID.String()},
	)

	if response != nil || status.Code(err) != codes.NotFound {
		t.Errorf("response = %v, error = %v; want NotFound", response, err)
	}
}
