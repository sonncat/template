package rpcerror

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/sonncat/template/internal/domain"
)

type internalError struct {
	cause error
}

func (e *internalError) Error() string {
	return e.GRPCStatus().Err().Error()
}

func (e *internalError) Unwrap() error {
	return e.cause
}

func (e *internalError) GRPCStatus() *status.Status {
	return status.New(codes.Internal, "internal server error")
}

// InternalCause возвращает исходную ошибку, скрытую от gRPC-клиента
func InternalCause(err error) error {
	var internal *internalError
	if errors.As(err, &internal) {
		return internal.cause
	}
	return nil
}

// FromDomain переводит ошибки приложения в статусы gRPC
func FromDomain(err error) error {
	if err == nil {
		return nil
	}

	var validationErr *domain.ValidationError

	switch {
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "request canceled")
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "request deadline exceeded")
	case errors.As(err, &validationErr):
		return status.Error(codes.InvalidArgument, validationErr.Error())
	case errors.Is(err, domain.ErrInvalidRequest):
		return status.Error(codes.InvalidArgument, "invalid request")
	case errors.Is(err, domain.ErrTripNotFound):
		return status.Error(codes.NotFound, "trip not found")
	case errors.Is(err, domain.ErrTripCompleted):
		return status.Error(codes.FailedPrecondition, "trip already completed")
	case errors.Is(err, domain.ErrDriverBusy):
		return status.Error(codes.AlreadyExists, "driver already has an active trip")
	default:
		return &internalError{cause: err}
	}
}
