package kafka

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/sonncat/template/internal/model"
)

//go:generate go tool mockgen -source=producer.go -destination=producer_mocks_test.go -package=kafka

const tripCompletedEventType = "trip.completed"

type recordProducer interface {
	ProduceSync(ctx context.Context, records ...*kgo.Record) kgo.ProduceResults
}

type tripCompletedEvent struct {
	EventID    string    `json:"event_id"`
	EventType  string    `json:"event_type"`
	TripID     uuid.UUID `json:"trip_id"`
	UserID     uuid.UUID `json:"user_id"`
	DriverID   uuid.UUID `json:"driver_id"`
	Price      int64     `json:"price"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	OccurredAt time.Time `json:"occurred_at"`
}

// Producer публикует события поездок в Kafka
type Producer struct {
	client  *kgo.Client
	sender  recordProducer
	topic   string
	timeout time.Duration
	tracer  trace.Tracer
}

// NewProducer создаёт клиент брокера
func NewProducer(brokers []string, topic string, timeout time.Duration, tracer trace.Tracer) (*Producer, error) {
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	if err != nil {
		return nil, fmt.Errorf("create Kafka producer: %w", err)
	}

	return &Producer{
		client:  client,
		sender:  client,
		topic:   topic,
		timeout: timeout,
		tracer:  tracer,
	}, nil
}

// Close закрывает клиент брокера
func (p *Producer) Close() {
	p.client.Close()
}

// PublishCompleted публикует событие завершённой поездки
func (p *Producer) PublishCompleted(ctx context.Context, trip *model.Trip) error {
	if trip == nil || trip.FinishedAt == nil {
		return fmt.Errorf("create trip completed event: finished trip is required")
	}

	tracer := p.tracer
	if tracer == nil {
		tracer = noop.NewTracerProvider().Tracer("trip-service/events")
	}
	ctx, span := tracer.Start(ctx, "publish "+p.topic, trace.WithSpanKind(trace.SpanKindProducer), trace.WithAttributes(attribute.String("messaging.system", "kafka"), attribute.String("messaging.destination.name", p.topic)))
	defer span.End()

	eventID := uuid.NewString()

	event := tripCompletedEvent{
		EventID:    eventID,
		EventType:  tripCompletedEventType,
		TripID:     trip.ID,
		UserID:     trip.UserID,
		DriverID:   trip.DriverID,
		Price:      trip.Price,
		StartedAt:  trip.StartedAt.UTC(),
		FinishedAt: trip.FinishedAt.UTC(),
		OccurredAt: time.Now().UTC(),
	}

	body, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encode trip completed event: %w", err)
	}

	record := &kgo.Record{
		Topic: p.topic,
		Key:   []byte(trip.ID.String()),
		Value: body,
		Headers: []kgo.RecordHeader{
			{Key: "event_type", Value: []byte(tripCompletedEventType)},
			{Key: "event_id", Value: []byte(eventID)},
			{Key: "content-type", Value: []byte("application/json")},
		},
	}

	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, carrier)
	for key, value := range carrier {
		record.Headers = append(record.Headers, kgo.RecordHeader{Key: key, Value: []byte(value)})
	}

	publishCtx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	if err := p.sender.ProduceSync(publishCtx, record).FirstErr(); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "publish failed")
		return fmt.Errorf("publish trip completed event: %w", err)
	}

	return nil
}
