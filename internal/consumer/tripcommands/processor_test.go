package tripcommands

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/metric/noop"
	"go.uber.org/mock/gomock"
)

func testProcessor(t *testing.T, executor commandExecutor, sender dlqSender) *Processor {
	t.Helper()
	p, err := NewProcessor(executor, sender, "trip.commands.v1.dlq", time.Second, time.Second, noop.NewMeterProvider().Meter("test"), slog.New(slog.NewJSONHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestProcessorSendsInvalidMessageToDLQ(t *testing.T) {
	ctrl := gomock.NewController(t)
	executor := NewMockcommandExecutor(ctrl)
	sender := NewMockdlqSender(ctrl)
	input := &kgo.Record{Topic: "trip.commands.v1", Partition: 2, Offset: 42, Key: []byte("key"), Value: []byte("bad json")}
	sender.EXPECT().ProduceSync(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, records ...*kgo.Record) kgo.ProduceResults {
		if _, ok := ctx.Deadline(); !ok {
			t.Error("DLQ context has no deadline")
		}
		if len(records) != 1 {
			t.Fatalf("records = %d", len(records))
		}
		record := records[0]
		if record.Topic != "trip.commands.v1.dlq" || string(record.Key) != "key" || string(record.Value) != "bad json" {
			t.Errorf("unexpected DLQ record: %+v", record)
		}
		headers := make(map[string]string)
		for _, h := range record.Headers {
			headers[h.Key] = string(h.Value)
		}
		if headers["dlq.reason"] != "invalid_command" || headers["dlq.original_topic"] != input.Topic || headers["dlq.original_partition"] != "2" || headers["dlq.original_offset"] != "42" || headers["dlq.error"] == "" {
			t.Errorf("unexpected headers: %+v", headers)
		}
		if _, err := time.Parse(time.RFC3339Nano, headers["dlq.occurred_at"]); err != nil {
			t.Errorf("invalid occurred_at: %v", err)
		}
		return kgo.ProduceResults{{Record: record}}
	})
	if err := testProcessor(t, executor, sender).Handle(context.Background(), input); err != nil {
		t.Fatal(err)
	}
}

func TestProcessorReturnsDLQFailure(t *testing.T) {
	ctrl := gomock.NewController(t)
	executor := NewMockcommandExecutor(ctrl)
	sender := NewMockdlqSender(ctrl)
	want := errors.New("broker unavailable")
	sender.EXPECT().ProduceSync(gomock.Any(), gomock.Any()).Return(kgo.ProduceResults{{Err: want}})
	err := testProcessor(t, executor, sender).Handle(context.Background(), &kgo.Record{Value: []byte("bad")})
	if !errors.Is(err, want) || !strings.Contains(err.Error(), "DLQ") {
		t.Errorf("error = %v, want %v", err, want)
	}
}
