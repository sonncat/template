package addposition

import (
	"context"
	"time"

	"github.com/google/uuid"

	tripv1 "github.com/sonncat/template/internal/generated/trip/v1"
	"github.com/sonncat/template/internal/grpc/trip/convert"
	"github.com/sonncat/template/internal/grpc/trip/rpcerror"
	"github.com/sonncat/template/internal/model"
)

//go:generate go tool mockgen -source=handler.go -destination=handler_mocks_test.go -package=addposition

type positionUseCase interface {
	Execute(ctx context.Context, position *model.Position) (*model.Position, error)
}

type taskCanceller interface {
	Cancel(tripID uuid.UUID)
}

type positionSavedMetric interface {
	PositionSaved(ctx context.Context)
}

// Handler обрабатывает gRPC-запрос сохранения координаты
type Handler struct {
	usecase   positionUseCase
	canceller taskCanceller
	metrics   positionSavedMetric
	timeout   time.Duration
}

// New создаёт обработчик сохранения координаты
func New(
	usecase positionUseCase,
	canceller taskCanceller,
	metrics positionSavedMetric,
	timeout time.Duration,
) *Handler {
	return &Handler{
		usecase:   usecase,
		canceller: canceller,
		metrics:   metrics,
		timeout:   timeout,
	}
}

// Handle сохраняет координату и отменяет ожидающую задачу поездки
func (h *Handler) Handle(
	ctx context.Context,
	request *tripv1.AddPositionRequest,
) (*tripv1.Position, error) {
	position, err := convert.AddPositionRequest(request)
	if err != nil {
		return nil, rpcerror.FromDomain(err)
	}

	ctx, cancel := context.WithTimeout(ctx, h.timeout)
	defer cancel()

	saved, err := h.usecase.Execute(ctx, position)
	if err != nil {
		return nil, rpcerror.FromDomain(err)
	}

	h.canceller.Cancel(position.TripID)
	h.metrics.PositionSaved(ctx)

	return convert.Position(saved), nil
}
