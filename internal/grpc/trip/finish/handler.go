package finish

import (
	"context"

	"github.com/google/uuid"

	tripv1 "github.com/sonncat/template/internal/generated/trip/v1"
	"github.com/sonncat/template/internal/grpc/trip/convert"
	"github.com/sonncat/template/internal/grpc/trip/rpcerror"
	"github.com/sonncat/template/internal/model"
)

//go:generate go tool mockgen -source=handler.go -destination=handler_mocks_test.go -package=finish

type tripUseCase interface {
	Execute(ctx context.Context, id uuid.UUID) (*model.Trip, error)
}

// Handler обрабатывает gRPC-запрос завершения поездки
type Handler struct {
	usecase tripUseCase
}

// New создаёт обработчик завершения поездки
func New(usecase tripUseCase) *Handler {
	return &Handler{usecase: usecase}
}

// Handle завершает поездку по идентификатору
func (h *Handler) Handle(
	ctx context.Context,
	request *tripv1.FinishTripRequest,
) (*tripv1.Trip, error) {
	id, err := convert.UUID(request.GetTripId(), "trip_id")
	if err != nil {
		return nil, rpcerror.FromDomain(err)
	}

	result, err := h.usecase.Execute(ctx, id)
	if err != nil {
		return nil, rpcerror.FromDomain(err)
	}

	return convert.Trip(result), nil
}
