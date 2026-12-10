package get

import (
	"context"
	"time"

	"github.com/google/uuid"

	tripv1 "github.com/sonncat/template/internal/generated/trip/v1"
	"github.com/sonncat/template/internal/grpc/trip/convert"
	"github.com/sonncat/template/internal/grpc/trip/rpcerror"
	"github.com/sonncat/template/internal/model"
)

//go:generate go tool mockgen -source=handler.go -destination=handler_mocks_test.go -package=get

type tripUseCase interface {
	Execute(ctx context.Context, id uuid.UUID) (*model.Trip, error)
}

// Handler обрабатывает gRPC-запрос получения поездки
type Handler struct {
	usecase tripUseCase
	timeout time.Duration
}

// New создаёт обработчик получения поездки
func New(usecase tripUseCase, timeout time.Duration) *Handler {
	return &Handler{usecase: usecase, timeout: timeout}
}

// Handle получает поездку по идентификатору
func (h *Handler) Handle(
	ctx context.Context,
	request *tripv1.GetTripRequest,
) (*tripv1.Trip, error) {
	id, err := convert.UUID(request.GetTripId(), "trip_id")
	if err != nil {
		return nil, rpcerror.FromDomain(err)
	}

	ctx, cancel := context.WithTimeout(ctx, h.timeout)
	defer cancel()

	result, err := h.usecase.Execute(ctx, id)
	if err != nil {
		return nil, rpcerror.FromDomain(err)
	}

	return convert.Trip(result), nil
}
