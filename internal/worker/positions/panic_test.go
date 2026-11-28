package positions

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/mock/gomock"

	"github.com/sonncat/template/internal/model"
)

func TestWorkerRecoversFromPanicAndContinues(t *testing.T) {
	first := model.StaleTrip{
		TripID:   uuid.New(),
		DriverID: uuid.New(),
	}
	second := model.StaleTrip{
		TripID:   uuid.New(),
		DriverID: uuid.New(),
	}

	reader := newMockStaleReader(t, []model.StaleTrip{first, second})

	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))

	scanner := NewScanner(reader, time.Minute, 2, logger)

	metrics := &recordedMetrics{
		checks:   make(map[string]int),
		requests: make(map[string]int),
	}

	scanner.SetObservability(metrics, noop.NewTracerProvider().Tracer("test"))
	scanner.Scan(context.Background())

	ctrl := gomock.NewController(t)
	push := NewMockpositionRequester(ctrl)

	gomock.InOrder(
		push.EXPECT().
			RequestPosition(gomock.Any(), first.TripID, first.DriverID).
			DoAndReturn(func(context.Context, uuid.UUID, uuid.UUID) error {
				panic("test panic")
			}),
		push.EXPECT().
			RequestPosition(gomock.Any(), second.TripID, second.DriverID).
			Return(nil),
	)

	pool := NewWorkerPool(context.Background(), scanner, push, time.Second, logger)
	pool.Start(1)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := pool.Stop(ctx); err != nil {
		t.Fatalf("stop pool: %v", err)
	}

	metrics.mu.Lock()
	errorCount := metrics.requests["error"]
	successCount := metrics.requests["success"]
	metrics.mu.Unlock()

	if errorCount != 1 || successCount != 1 {
		t.Errorf(
			"metrics: error = %d, success = %d; want 1 and 1",
			errorCount,
			successCount,
		)
	}

	if got := pool.ActiveWorkers(); got != 0 {
		t.Errorf("active workers = %d, want 0", got)
	}

	scanner.queue.mu.Lock()
	_, firstPending := scanner.queue.pending[first.TripID]
	_, secondPending := scanner.queue.pending[second.TripID]
	scanner.queue.mu.Unlock()

	if firstPending || secondPending {
		t.Error("processed tasks remain pending")
	}

	if !strings.Contains(logs.String(), "test panic") {
		t.Error("panic value is missing from log")
	}
	if !strings.Contains(logs.String(), "goroutine") {
		t.Error("stack trace is missing from log")
	}
}
