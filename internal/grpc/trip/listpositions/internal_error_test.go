package listpositions

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	tripv1 "github.com/sonncat/template/internal/generated/trip/v1"
)

func TestHandleHidesInternalError(t *testing.T) {
	usecase := NewMockpositionUseCase(gomock.NewController(t))
	id := uuid.New()
	usecase.EXPECT().Execute(gomock.Any(), id).Return(nil, errors.New("database details"))
	response, err := New(usecase, time.Second).Handle(context.Background(), &tripv1.ListPositionsRequest{TripId: id.String()})
	if response != nil || status.Code(err) != codes.Internal || status.Convert(err).Message() != "internal server error" {
		t.Fatalf("response = %v, error = %v", response, err)
	}
}
