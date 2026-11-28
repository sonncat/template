package positions

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync/atomic"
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

func TestWorkerRecoversFromPanicBeforeProcessing(t *testing.T) {
	first := model.StaleTrip{
		TripID:   uuid.New(),
		DriverID: uuid.New(),
	}
	second := model.StaleTrip{
		TripID:   uuid.New(),
		DriverID: uuid.New(),
	}

	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))

	reader := newMockStaleReader(t, nil)
	scanner := NewScanner(reader, time.Minute, 2, logger)

	var clockCalls atomic.Int32

	scanner.ConfigureRequestCooldown(30*time.Second, func() time.Time {
		if clockCalls.Add(1) == 1 {
			panic("clock panic")
		}

		return time.Date(2026, time.November, 29, 12, 0, 0, 0, time.UTC)
	})

	metrics := &recordedMetrics{
		checks:   make(map[string]int),
		requests: make(map[string]int),
	}

	scanner.SetObservability(metrics, noop.NewTracerProvider().Tracer("test"))

	if got := scanner.queue.enqueue(first); got != queued {
		t.Fatalf("enqueue first = %v, want queued", got)
	}
	if got := scanner.queue.enqueue(second); got != queued {
		t.Fatalf("enqueue second = %v, want queued", got)
	}

	// Для первой поездки ready вызовет часы и получит панику
	scanner.cooldown.mu.Lock()
	scanner.cooldown.until[first.TripID] = time.Date(
		2026, time.November, 29, 12, 1, 0, 0, time.UTC,
	)
	scanner.cooldown.mu.Unlock()

	ctrl := gomock.NewController(t)
	push := NewMockpositionRequester(ctrl)

	// После паники воркер должен обработать вторую поездку
	push.EXPECT().
		RequestPosition(gomock.Any(), second.TripID, second.DriverID).
		Return(nil).
		Times(1)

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

	scanner.queue.mu.Lock()
	_, firstPending := scanner.queue.pending[first.TripID]
	_, secondPending := scanner.queue.pending[second.TripID]
	scanner.queue.mu.Unlock()

	if firstPending || secondPending {
		t.Error("processed tasks remain pending")
	}

	if got := pool.ActiveWorkers(); got != 0 {
		t.Errorf("active workers = %d, want 0", got)
	}

	if !strings.Contains(logs.String(), "clock panic") {
		t.Error("panic value is missing from log")
	}
	if !strings.Contains(logs.String(), "goroutine") {
		t.Error("stack trace is missing from log")
	}
}
