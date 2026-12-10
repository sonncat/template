package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/metric/noop"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/sonncat/template/internal/grpc/trip/rpcerror"
)

func TestUnaryLogsInternalCauseWithoutExposingIt(t *testing.T) {
	var logs bytes.Buffer
	provider := sdktrace.NewTracerProvider()
	defer func() { _ = provider.Shutdown(context.Background()) }()
	interceptor, err := NewUnary(slog.New(slog.NewJSONHandler(&logs, nil)), provider.Tracer("test"), noop.NewMeterProvider().Meter("test"), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	want := errors.New("database failure detail")
	_, err = interceptor(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: testGetTripMethod}, func(context.Context, any) (any, error) {
		return nil, rpcerror.FromDomain(want)
	})
	if status.Code(err) != codes.Internal || status.Convert(err).Message() != "internal server error" || !errors.Is(err, want) {
		t.Fatalf("unexpected client error: %v", err)
	}
	entries := strings.Split(strings.TrimSpace(logs.String()), "\n")
	if len(entries) != 2 {
		t.Fatalf("expected one error and one request log, got %s", logs.String())
	}
	var entry map[string]any
	if err := json.Unmarshal([]byte(entries[0]), &entry); err != nil {
		t.Fatal(err)
	}
	if entry["level"] != "ERROR" || entry["error"] != want.Error() || entry["trace_id"] == "" || entry["span_id"] == "" || entry["trace_id"] == nil || entry["span_id"] == nil {
		t.Fatalf("unexpected error log: %v", entry)
	}
}
