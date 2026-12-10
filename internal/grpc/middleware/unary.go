package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	grpccodes "google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/sonncat/template/internal/grpc/trip/rpcerror"
)

type metadataCarrier metadata.MD

func (c metadataCarrier) Get(key string) string {
	values := metadata.MD(c).Get(key)
	if len(values) == 0 {
		return ""
	}

	return values[0]
}

func (c metadataCarrier) Set(key, value string) {
	metadata.MD(c).Set(key, value)
}

func (c metadataCarrier) Keys() []string {
	keys := make([]string, 0, len(c))
	for key := range c {
		keys = append(keys, key)
	}

	return keys
}

// NewUnary создаёт interceptor наблюдения за входящими gRPC-вызовами
func NewUnary(
	logger *slog.Logger,
	tracer trace.Tracer,
	meter metric.Meter,
	timeout time.Duration,
) (grpc.UnaryServerInterceptor, error) {
	duration, err := meter.Float64Histogram(
		"rpc.server.duration",
		metric.WithDescription("Duration of incoming gRPC calls"),
		metric.WithUnit("s"),
		metric.WithExplicitBucketBoundaries(
			0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5,
		),
	)
	if err != nil {
		return nil, fmt.Errorf("create gRPC duration histogram: %w", err)
	}

	return func(
		ctx context.Context,
		request any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (response any, resultErr error) {
		started := time.Now()

		if md, ok := metadata.FromIncomingContext(ctx); ok {
			ctx = propagation.TraceContext{}.Extract(ctx, metadataCarrier(md))
		}

		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()

		ctx, span := tracer.Start(
			ctx,
			info.FullMethod,
			trace.WithSpanKind(trace.SpanKindServer),
		)
		defer span.End()

		defer func() {
			spanContext := span.SpanContext()
			if recovered := recover(); recovered != nil {
				logger.ErrorContext(
					ctx,
					"gRPC handler panic",
					"method", info.FullMethod,
					"panic", recovered,
					"stack", string(debug.Stack()),
					"trace_id", spanContext.TraceID().String(),
					"span_id", spanContext.SpanID().String(),
				)

				response = nil
				resultErr = status.Error(grpccodes.Internal, "internal server error")
			}

			if cause := rpcerror.InternalCause(resultErr); cause != nil {
				logger.ErrorContext(ctx, "gRPC internal error", "method", info.FullMethod, "error", cause, "trace_id", spanContext.TraceID().String(), "span_id", spanContext.SpanID().String())
			}

			code := status.Code(resultErr)
			if resultErr != nil {
				span.SetStatus(codes.Error, code.String())
			}

			method := info.FullMethod
			if index := strings.LastIndex(method, "/"); index >= 0 {
				method = method[index+1:]
			}

			duration.Record(
				ctx,
				time.Since(started).Seconds(),
				metric.WithAttributes(
					attribute.String("rpc.method", method),
					attribute.Int("rpc.grpc.status_code", int(code)),
				),
			)

			logger.InfoContext(
				ctx,
				"gRPC request handled",
				"method", info.FullMethod,
				"status", code.String(),
				"duration_ms", time.Since(started).Milliseconds(),
				"trace_id", spanContext.TraceID().String(),
				"span_id", spanContext.SpanID().String(),
			)
		}()

		response, resultErr = handler(ctx, request)
		return response, resultErr
	}, nil
}
