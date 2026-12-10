package addposition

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
	"google.golang.org/protobuf/types/known/timestamppb"

	tripv1 "github.com/sonncat/template/internal/generated/trip/v1"
)

func TestHandleHidesInternalError(t *testing.T) {
	ctrl := gomock.NewController(t)
	usecase := NewMockpositionUseCase(ctrl)
	usecase.EXPECT().Execute(gomock.Any(), gomock.Any()).Return(nil, errors.New("database details"))
	request := &tripv1.AddPositionRequest{TripId: uuid.NewString(), Coordinates: &tripv1.Coordinates{Latitude: proto.Float64(0), Longitude: proto.Float64(0)}, RecordedAt: timestamppb.Now()}
	response, err := New(usecase, NewMocktaskCanceller(ctrl), NewMockpositionSavedMetric(ctrl), time.Second).Handle(context.Background(), request)
	if response != nil || status.Code(err) != codes.Internal || status.Convert(err).Message() != "internal server error" {
		t.Fatalf("response = %v, error = %v", response, err)
	}
}
