package rpcerror

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/sonncat/template/internal/domain"
)

func TestFromDomain(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want codes.Code
	}{
		{
			name: "validation",
			err:  &domain.ValidationError{Field: "trip_id", Message: "is required"},
			want: codes.InvalidArgument,
		},
		{
			name: "invalid request",
			err:  domain.ErrInvalidRequest,
			want: codes.InvalidArgument,
		},
		{
			name: "wrapped trip not found",
			err:  fmt.Errorf("get trip: %w", domain.ErrTripNotFound),
			want: codes.NotFound,
		},
		{
			name: "trip completed",
			err:  domain.ErrTripCompleted,
			want: codes.FailedPrecondition,
		},
		{
			name: "driver busy",
			err:  domain.ErrDriverBusy,
			want: codes.AlreadyExists,
		},
		{
			name: "canceled",
			err:  context.Canceled,
			want: codes.Canceled,
		},
		{
			name: "deadline exceeded",
			err:  context.DeadlineExceeded,
			want: codes.DeadlineExceeded,
		},
		{
			name: "unknown error",
			err:  errors.New("database details"),
			want: codes.Internal,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FromDomain(tt.err)
			if code := status.Code(got); code != tt.want {
				t.Errorf("status code = %v, want %v", code, tt.want)
			}
		})
	}

	if err := FromDomain(nil); err != nil {
		t.Errorf("FromDomain(nil) = %v, want nil", err)
	}
}

func TestFromDomainHidesInternalError(t *testing.T) {
	err := FromDomain(errors.New("database details"))

	if got := status.Convert(err).Message(); got != "internal server error" {
		t.Errorf("message = %q, want %q", got, "internal server error")
	}
}
