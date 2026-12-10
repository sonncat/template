package listpositions

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/sonncat/template/internal/domain"
	tripv1 "github.com/sonncat/template/internal/generated/trip/v1"
	"github.com/sonncat/template/internal/grpc/trip/convert"
	"github.com/sonncat/template/internal/grpc/trip/rpcerror"
	"github.com/sonncat/template/internal/model"
)

//go:generate go tool mockgen -source=handler.go -destination=handler_mocks_test.go -package=listpositions

type positionUseCase interface {
	Execute(ctx context.Context, tripID uuid.UUID) ([]model.Position, error)
}

// Handler обрабатывает gRPC-запрос получения координат поездки
type Handler struct {
	usecase positionUseCase
	timeout time.Duration
}

// New создаёт обработчик получения координат
func New(usecase positionUseCase, timeout time.Duration) *Handler {
	return &Handler{
		usecase: usecase,
		timeout: timeout,
	}
}

// Handle возвращает координаты поездки с учётом параметров запроса
func (h *Handler) Handle(
	ctx context.Context,
	request *tripv1.ListPositionsRequest,
) (*tripv1.ListPositionsResponse, error) {
	tripID, err := convert.UUID(request.GetTripId(), "trip_id")
	if err != nil {
		return nil, rpcerror.FromDomain(err)
	}

	from, to, err := validateRange(request)
	if err != nil {
		return nil, rpcerror.FromDomain(err)
	}

	if request.GetLimit() < 0 {
		return nil, rpcerror.FromDomain(&domain.ValidationError{
			Field:   "limit",
			Message: "must not be negative",
		})
	}

	ctx, cancel := context.WithTimeout(ctx, h.timeout)
	defer cancel()

	positions, err := h.usecase.Execute(ctx, tripID)
	if err != nil {
		return nil, rpcerror.FromDomain(err)
	}

	result := make([]*tripv1.Position, 0)

	for i := range positions {
		position := &positions[i]

		if from != nil && position.RecordedAt.Before(*from) {
			continue
		}

		if to != nil && position.RecordedAt.After(*to) {
			continue
		}

		result = append(result, convert.Position(position))

		if request.GetLimit() > 0 && len(result) >= int(request.GetLimit()) {
			break
		}
	}

	return &tripv1.ListPositionsResponse{Positions: result}, nil
}

func validateRange(request *tripv1.ListPositionsRequest) (*time.Time, *time.Time, error) {
	var from *time.Time
	var to *time.Time

	if value := request.GetFrom(); value != nil {
		if err := value.CheckValid(); err != nil {
			return nil, nil, &domain.ValidationError{
				Field:   "from",
				Message: "invalid timestamp",
			}
		}

		parsed := value.AsTime()
		from = &parsed
	}

	if value := request.GetTo(); value != nil {
		if err := value.CheckValid(); err != nil {
			return nil, nil, &domain.ValidationError{
				Field:   "to",
				Message: "invalid timestamp",
			}
		}

		parsed := value.AsTime()
		to = &parsed
	}

	if from != nil && to != nil && from.After(*to) {
		return nil, nil, &domain.ValidationError{
			Field:   "from",
			Message: "must not be later than to",
		}
	}

	return from, to, nil
}
