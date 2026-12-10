package tripfinish

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/metric/noop"
	"go.uber.org/mock/gomock"

	"github.com/sonncat/template/internal/domain"
	"github.com/sonncat/template/internal/model"
)

func newTestService(
	t *testing.T,
	next finishUseCase,
	publisher eventPublisher,
) *Service {
	t.Helper()

	meter := noop.NewMeterProvider().Meter("test")
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	service, err := New(next, publisher, meter, logger, "trip.events.v1")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	return service
}

func TestExecutePublishesAfterFinish(t *testing.T) {
	ctrl := gomock.NewController(t)
	next := NewMockfinishUseCase(ctrl)
	publisher := NewMockeventPublisher(ctrl)

	id := uuid.New()
	trip := &model.Trip{ID: id}

	gomock.InOrder(
		next.EXPECT().Execute(gomock.Any(), id).Return(trip, nil),
		publisher.EXPECT().PublishCompleted(gomock.Any(), trip).Return(nil),
	)

	got, err := newTestService(t, next, publisher).Execute(context.Background(), id)
	if err != nil || got != trip {
		t.Errorf("Execute() = %v, %v; want trip and nil", got, err)
	}
}

func TestExecuteKeepsSuccessfulFinishWhenPublishFails(t *testing.T) {
	ctrl := gomock.NewController(t)
	next := NewMockfinishUseCase(ctrl)
	publisher := NewMockeventPublisher(ctrl)

	id := uuid.New()
	trip := &model.Trip{ID: id}

	next.EXPECT().Execute(gomock.Any(), id).Return(trip, nil)
	publisher.EXPECT().
		PublishCompleted(gomock.Any(), trip).
		Return(errors.New("broker unavailable"))

	got, err := newTestService(t, next, publisher).Execute(context.Background(), id)
	if err != nil || got != trip {
		t.Errorf("Execute() = %v, %v; want trip and nil", got, err)
	}
}

func TestExecuteDoesNotPublishWhenFinishFails(t *testing.T) {
	ctrl := gomock.NewController(t)
	next := NewMockfinishUseCase(ctrl)
	publisher := NewMockeventPublisher(ctrl)

	id := uuid.New()

	next.EXPECT().
		Execute(gomock.Any(), id).
		Return(nil, domain.ErrTripCompleted)

	got, err := newTestService(t, next, publisher).Execute(context.Background(), id)
	if got != nil || !errors.Is(err, domain.ErrTripCompleted) {
		t.Errorf("Execute() = %v, %v; want ErrTripCompleted", got, err)
	}
}
