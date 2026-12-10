package tripfinish

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/sonncat/template/internal/model"
)

//go:generate go tool mockgen -source=finish.go -destination=finish_mocks_test.go -package=tripfinish

type finishUseCase interface {
	Execute(ctx context.Context, id uuid.UUID) (*model.Trip, error)
}

type eventPublisher interface {
	PublishCompleted(ctx context.Context, trip *model.Trip) error
}

// Service завершает поездку и публикует событие после сохранения
type Service struct {
	next      finishUseCase
	publisher eventPublisher
	published metric.Int64Counter
	duration  metric.Float64Histogram
	logger    *slog.Logger
	topic     string
	dbTimeout time.Duration
}

// New создаёт обёртку завершения поездки
func New(
	next finishUseCase,
	publisher eventPublisher,
	meter metric.Meter,
	logger *slog.Logger,
	topic string,
	dbTimeout time.Duration,
) (*Service, error) {
	published, err := meter.Int64Counter(
		"tripgo.events.published",
		metric.WithDescription("Published trip events"),
	)
	if err != nil {
		return nil, fmt.Errorf("create published events counter: %w", err)
	}

	duration, err := meter.Float64Histogram(
		"messaging.publish.duration",
		metric.WithDescription("Duration of event publication"),
		metric.WithUnit("s"),
		metric.WithExplicitBucketBoundaries(
			0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5,
		),
	)
	if err != nil {
		return nil, fmt.Errorf("create publish duration histogram: %w", err)
	}

	return &Service{
		next:      next,
		publisher: publisher,
		published: published,
		duration:  duration,
		logger:    logger,
		topic:     topic,
		dbTimeout: dbTimeout,
	}, nil
}

// Execute завершает поездку и пытается отправить событие
func (s *Service) Execute(ctx context.Context, id uuid.UUID) (*model.Trip, error) {
	dbCtx, cancel := context.WithTimeout(ctx, s.dbTimeout)
	trip, err := s.next.Execute(dbCtx, id)
	cancel()
	if err != nil {
		return nil, err
	}

	started := time.Now()
	publishErr := s.publisher.PublishCompleted(ctx, trip)

	s.duration.Record(
		ctx,
		time.Since(started).Seconds(),
		metric.WithAttributes(
			attribute.String("messaging.destination.name", s.topic),
		),
	)

	result := "ok"
	if publishErr != nil {
		result = "error"

		spanContext := trace.SpanContextFromContext(ctx)
		s.logger.ErrorContext(
			ctx,
			"publish trip completed event",
			"trip_id", id,
			"trace_id", spanContext.TraceID().String(),
			"span_id", spanContext.SpanID().String(),
			"error", publishErr,
		)
	}

	s.published.Add(
		ctx,
		1,
		metric.WithAttributes(
			attribute.String("event_type", "trip.completed"),
			attribute.String("result", result),
		),
	)

	return trip, nil
}
