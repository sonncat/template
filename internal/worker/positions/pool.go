package positions

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

//go:generate go tool mockgen -source=pool.go -destination=pool_mocks_test.go -package=positions
type positionRequester interface {
	RequestPosition(ctx context.Context, tripID, driverID uuid.UUID) error
}

// WorkerPool обрабатывает задачи из очереди сканера
type WorkerPool struct {
	scanner *Scanner
	push    positionRequester
	timeout time.Duration
	logger  *slog.Logger

	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
	active atomic.Int64
}

// NewWorkerPool создаёт пул. Воркеры запускаются отдельно вызовом Start
func NewWorkerPool(
	parentCtx context.Context,
	scanner *Scanner,
	push positionRequester,
	timeout time.Duration,
	logger *slog.Logger,
) *WorkerPool {
	ctx, cancel := context.WithCancel(parentCtx)

	return &WorkerPool{
		scanner: scanner,
		push:    push,
		timeout: timeout,
		logger:  logger,
		ctx:     ctx,
		cancel:  cancel,
		done:    make(chan struct{}),
	}
}

// Start запускает фиксированное число воркеров
// Вызывать один раз при запуске приложения
func (p *WorkerPool) Start(workers int) {
	p.logger.Info("position workers started", "workers", workers)

	var wg sync.WaitGroup

	for range workers {
		wg.Add(1)

		go func() {
			defer wg.Done()
			p.runWorker()
		}()
	}

	go func() {
		wg.Wait()
		p.logger.Info("position workers stopped")
		close(p.done)
	}()
}

// ActiveWorkers возвращает число воркеров, занятых запросами
func (p *WorkerPool) ActiveWorkers() int64 {
	return p.active.Load()
}

func (p *WorkerPool) runWorker() {
	for {
		select {
		case <-p.ctx.Done():
			return

		case item, ok := <-p.scanner.queue.channel:
			if !ok {
				return
			}

			p.handleTask(item)
		}
	}
}

func (p *WorkerPool) handleTask(item *task) {
	started := time.Now()

	defer func() {
		if value := recover(); value != nil {
			// finish удаляет только эту задачу и не затрагивает более новую
			p.scanner.queue.finish(item)

			err := fmt.Errorf("position worker panic: %v", value)

			p.logger.ErrorContext(
				p.ctx,
				"position worker panic",
				"trip_id", item.trip.TripID,
				"trace_id", item.span.TraceID().String(),
				"span_id", item.span.SpanID().String(),
				"error", err,
				"stack", string(debug.Stack()),
			)

			if p.scanner.metrics != nil {
				p.scanner.metrics.PositionRequest(
					p.ctx,
					"error",
					time.Since(started),
				)
			}
		}
	}()

	if !p.scanner.queue.claim(item) {
		if p.scanner.metrics != nil {
			p.scanner.metrics.PositionRequest(p.ctx, "cancelled", 0)
		}
		return
	}

	if p.scanner.cooldown != nil && !p.scanner.cooldown.ready(item.trip.TripID) {
		p.scanner.queue.finish(item)
		return
	}

	p.processTask(item)
}

func (p *WorkerPool) processTask(item *task) {
	p.active.Add(1)
	defer p.active.Add(-1)
	defer p.scanner.queue.finish(item)

	ctx, cancel := context.WithTimeout(p.ctx, p.timeout)
	defer cancel()

	started := time.Now()

	var taskErr error
	var workerSpan trace.Span
	var pushSpan trace.Span
	panicked := false

	defer func() {
		if value := recover(); value != nil {
			panicked = true
			taskErr = fmt.Errorf("position worker panic: %v", value)

			spanContext := trace.SpanContextFromContext(ctx)

			p.logger.ErrorContext(
				ctx,
				"position worker panic",
				"trip_id", item.trip.TripID,
				"trace_id", spanContext.TraceID().String(),
				"span_id", spanContext.SpanID().String(),
				"error", taskErr,
				"stack", string(debug.Stack()),
			)
		}

		if taskErr != nil {
			if pushSpan != nil {
				pushSpan.RecordError(taskErr)
				pushSpan.SetStatus(codes.Error, "position request failed")
			}

			if workerSpan != nil {
				workerSpan.RecordError(taskErr)
				workerSpan.SetStatus(codes.Error, "position request failed")
			}
		}

		if p.scanner.metrics != nil {
			result := "success"
			if taskErr != nil {
				result = "error"
			}

			p.scanner.metrics.PositionRequest(ctx, result, time.Since(started))
		}

		if pushSpan != nil {
			pushSpan.End()
		}
		if workerSpan != nil {
			workerSpan.End()
		}

		if taskErr != nil && !panicked {
			spanContext := trace.SpanContextFromContext(ctx)

			p.logger.WarnContext(
				ctx,
				"request position",
				"trip_id", item.trip.TripID,
				"trace_id", spanContext.TraceID().String(),
				"span_id", spanContext.SpanID().String(),
				"error", taskErr,
			)
		}
	}()

	options := []trace.SpanStartOption{trace.WithNewRoot()}
	if item.span.IsValid() {
		options = append(options, trace.WithLinks(trace.Link{
			SpanContext: item.span,
		}))
	}

	ctx, workerSpan = p.scanner.tracer.Start(
		ctx,
		"positions.process",
		options...,
	)

	var pushCtx context.Context
	pushCtx, pushSpan = p.scanner.tracer.Start(
		ctx,
		"push.request_position",
		trace.WithSpanKind(trace.SpanKindClient),
	)

	if p.scanner.cooldown != nil {
		defer p.scanner.cooldown.mark(item.trip.TripID)
	}

	taskErr = p.push.RequestPosition(
		pushCtx,
		item.trip.TripID,
		item.trip.DriverID,
	)
}

// Cancel отменяет обработку задач при принудительной остановке
func (p *WorkerPool) Cancel() {
	p.cancel()
}

// Stop закрывает очередь после остановки сканера и ждёт воркеров
func (p *WorkerPool) Stop(ctx context.Context) error {
	close(p.scanner.queue.channel)

	select {
	case <-p.done:
		p.cancel()
		return nil

	case <-ctx.Done():
		p.cancel()
		return ctx.Err()
	}
}
