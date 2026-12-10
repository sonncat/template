package kafka

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"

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
}

// NewProducer создаёт клиент брокера
func NewProducer(brokers []string, topic string, timeout time.Duration) (*Producer, error) {
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	if err != nil {
		return nil, fmt.Errorf("create Kafka producer: %w", err)
	}

	return &Producer{
		client:  client,
		sender:  client,
		topic:   topic,
		timeout: timeout,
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

	publishCtx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	if err := p.sender.ProduceSync(publishCtx, record).FirstErr(); err != nil {
		return fmt.Errorf("publish trip completed event: %w", err)
	}

	return nil
}
