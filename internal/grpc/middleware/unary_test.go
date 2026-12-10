package middleware

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"go.opentelemetry.io/otel/metric/noop"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const testGetTripMethod = "/tripgo.trip.v1.TripService/GetTrip"

func newTestInterceptor(t *testing.T) grpc.UnaryServerInterceptor {
	t.Helper()

	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	tracer := tracenoop.NewTracerProvider().Tracer("test")
	meter := noop.NewMeterProvider().Meter("test")

	interceptor, err := NewUnary(logger, tracer, meter, time.Second)
	if err != nil {
		t.Fatalf("NewUnary() error = %v", err)
	}

	return interceptor
}

func TestUnaryCallsHandlerWithDeadline(t *testing.T) {
	interceptor := newTestInterceptor(t)

	info := &grpc.UnaryServerInfo{
		FullMethod: testGetTripMethod,
	}

	response, err := interceptor(
		context.Background(),
		"request",
		info,
		func(ctx context.Context, request any) (any, error) {
			if _, ok := ctx.Deadline(); !ok {
				t.Error("handler context has no deadline")
			}

			return request, nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if response != "request" {
		t.Errorf("response = %v, want request", response)
	}
}

func TestUnaryRecoversPanic(t *testing.T) {
	interceptor := newTestInterceptor(t)

	info := &grpc.UnaryServerInfo{
		FullMethod: testGetTripMethod,
	}

	response, err := interceptor(
		context.Background(),
		nil,
		info,
		func(context.Context, any) (any, error) {
			panic("test panic")
		},
	)

	if response != nil {
		t.Errorf("response = %v, want nil", response)
	}

	if code := status.Code(err); code != codes.Internal {
		t.Errorf("status = %v, want %v", code, codes.Internal)
	}
}
