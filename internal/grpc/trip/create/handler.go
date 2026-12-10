package create

import (
	"context"
	"time"

	tripv1 "github.com/sonncat/template/internal/generated/trip/v1"
	"github.com/sonncat/template/internal/grpc/trip/convert"
	"github.com/sonncat/template/internal/grpc/trip/rpcerror"
	"github.com/sonncat/template/internal/model"
)

//go:generate go tool mockgen -source=handler.go -destination=handler_mocks_test.go -package=create

type tripUseCase interface {
	Execute(ctx context.Context, newTrip *model.Trip) (*model.Trip, error)
}

// Handler обрабатывает gRPC-запрос создания поездки
type Handler struct {
	usecase tripUseCase
	timeout time.Duration
}

// New создаёт обработчик создания поездки
func New(usecase tripUseCase, timeout time.Duration) *Handler {
	return &Handler{usecase: usecase, timeout: timeout}
}

// Handle преобразует запрос, вызывает use case и возвращает ответ
func (h *Handler) Handle(
	ctx context.Context,
	request *tripv1.CreateTripRequest,
) (*tripv1.Trip, error) {
	newTrip, err := convert.CreateTripRequest(request)
	if err != nil {
		return nil, rpcerror.FromDomain(err)
	}

	ctx, cancel := context.WithTimeout(ctx, h.timeout)
	defer cancel()

	created, err := h.usecase.Execute(ctx, newTrip)
	if err != nil {
		return nil, rpcerror.FromDomain(err)
	}

	return convert.Trip(created), nil
}
