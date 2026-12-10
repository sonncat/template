package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.uber.org/mock/gomock"

	"github.com/sonncat/template/internal/model"
)

const testEventsTopic = "trip.events.v1"

func TestPublishCompleted(t *testing.T) {
	ctrl := gomock.NewController(t)
	sender := NewMockrecordProducer(ctrl)

	startedAt := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	finishedAt := startedAt.Add(time.Hour)

	trip := &model.Trip{
		ID:         uuid.New(),
		UserID:     uuid.New(),
		DriverID:   uuid.New(),
		Price:      1450,
		StartedAt:  startedAt,
		FinishedAt: &finishedAt,
	}

	sender.EXPECT().
		ProduceSync(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, records ...*kgo.Record) kgo.ProduceResults {
			if _, ok := ctx.Deadline(); !ok {
				t.Error("publish context has no deadline")
			}

			if len(records) != 1 {
				t.Fatalf("records count = %d, want 1", len(records))
			}

			record := records[0]

			if record.Topic != testEventsTopic {
				t.Errorf("topic = %q", record.Topic)
			}

			if string(record.Key) != trip.ID.String() {
				t.Errorf("key = %q, want %s", record.Key, trip.ID)
			}

			var event tripCompletedEvent
			if err := json.Unmarshal(record.Value, &event); err != nil {
				t.Fatalf("decode event: %v", err)
			}

			if _, err := uuid.Parse(event.EventID); err != nil {
				t.Errorf("event_id = %q, want UUID", event.EventID)
			}

			if event.EventType != tripCompletedEventType ||
				event.TripID != trip.ID ||
				event.UserID != trip.UserID ||
				event.DriverID != trip.DriverID ||
				event.Price != trip.Price {
				t.Errorf("unexpected event: %+v", event)
			}

			if !event.StartedAt.Equal(startedAt) ||
				!event.FinishedAt.Equal(finishedAt) ||
				event.OccurredAt.IsZero() {
				t.Errorf("unexpected event times: %+v", event)
			}

			headers := make(map[string]string)
			for _, header := range record.Headers {
				headers[header.Key] = string(header.Value)
			}

			if headers["event_type"] != tripCompletedEventType ||
				headers["event_id"] != event.EventID ||
				headers["content-type"] != "application/json" {
				t.Errorf("unexpected headers: %+v", headers)
			}

			return kgo.ProduceResults{{Record: record}}
		})

	producer := &Producer{
		sender:  sender,
		topic:   testEventsTopic,
		timeout: time.Second,
	}

	if err := producer.PublishCompleted(context.Background(), trip); err != nil {
		t.Fatalf("PublishCompleted() error = %v", err)
	}
}

func TestPublishCompletedPreservesError(t *testing.T) {
	ctrl := gomock.NewController(t)
	sender := NewMockrecordProducer(ctrl)

	want := errors.New("broker unavailable")
	finishedAt := time.Date(2026, 12, 7, 11, 0, 0, 0, time.UTC)

	sender.EXPECT().
		ProduceSync(gomock.Any(), gomock.Any()).
		Return(kgo.ProduceResults{{Err: want}})

	producer := &Producer{
		sender:  sender,
		topic:   testEventsTopic,
		timeout: time.Second,
	}

	err := producer.PublishCompleted(context.Background(), &model.Trip{
		ID:         uuid.New(),
		FinishedAt: &finishedAt,
	})

	if !errors.Is(err, want) {
		t.Errorf("error = %v, want %v", err, want)
	}
}

func TestPublishCompletedRejectsMissingFinishTime(t *testing.T) {
	ctrl := gomock.NewController(t)
	sender := NewMockrecordProducer(ctrl)

	producer := &Producer{
		sender:  sender,
		topic:   testEventsTopic,
		timeout: time.Second,
	}

	if err := producer.PublishCompleted(context.Background(), &model.Trip{}); err == nil {
		t.Fatal("expected error for trip without finished_at")
	}
}
