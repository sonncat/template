package tripcommands

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/sonncat/template/internal/model"
)

//go:generate go tool mockgen -source=processor.go -destination=processor_mocks_test.go -package=tripcommands

type commandExecutor interface {
	Execute(ctx context.Context, commandID uuid.UUID, trip *model.Trip) (bool, error)
}

type dlqSender interface {
	ProduceSync(ctx context.Context, records ...*kgo.Record) kgo.ProduceResults
}

// Processor обрабатывает команду и отправляет необработанные сообщения в DLQ
type Processor struct {
	commands          commandExecutor
	dlq               dlqSender
	dlqTopic          string
	processingTimeout time.Duration
	publishTimeout    time.Duration
	consumed          metric.Int64Counter
	publishDuration   metric.Float64Histogram
	logger            *slog.Logger
	tracer            trace.Tracer
}

// NewProcessor создаёт обработчик сообщений
func NewProcessor(commands commandExecutor, dlq dlqSender, dlqTopic string, processingTimeout, publishTimeout time.Duration, meter metric.Meter, logger *slog.Logger, tracers ...trace.Tracer) (*Processor, error) {
	consumed, err := meter.Int64Counter("tripgo.commands.consumed", metric.WithDescription("Processed trip commands"))
	if err != nil {
		return nil, fmt.Errorf("create commands counter: %w", err)
	}
	publishDuration, err := meter.Float64Histogram(
		"messaging.publish.duration",
		metric.WithDescription("Duration of event publication"),
		metric.WithUnit("s"),
		metric.WithExplicitBucketBoundaries(0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5),
	)
	if err != nil {
		return nil, fmt.Errorf("create publish duration histogram: %w", err)
	}
	tracer := noop.NewTracerProvider().Tracer("trip-service/commands")
	if len(tracers) > 0 && tracers[0] != nil {
		tracer = tracers[0]
	}
	return &Processor{tracer: tracer, publishDuration: publishDuration, commands: commands, dlq: dlq, dlqTopic: dlqTopic, processingTimeout: processingTimeout, publishTimeout: publishTimeout, consumed: consumed, logger: logger}, nil
}

// Handle возвращает nil только после обработки или подтверждённой отправки в DLQ
func (p *Processor) Handle(ctx context.Context, record *kgo.Record) error {
	if record == nil {
		return fmt.Errorf("record is required")
	}
	carrier := propagation.MapCarrier{}
	for _, header := range record.Headers {
		carrier[header.Key] = string(header.Value)
	}
	ctx = propagation.TraceContext{}.Extract(ctx, carrier)
	ctx, span := p.tracer.Start(ctx, "process "+record.Topic, trace.WithSpanKind(trace.SpanKindConsumer), trace.WithAttributes(attribute.String("messaging.system", "kafka"), attribute.String("messaging.destination.name", record.Topic)))
	defer span.End()
	commandID, trip, err := DecodeCommand(record.Value)
	reason := "invalid_command"
	if err == nil {
		var duplicate bool
		processCtx, cancel := context.WithTimeout(ctx, p.processingTimeout)
		duplicate, err = p.commands.Execute(processCtx, commandID, trip)
		cancel()
		if err == nil {
			result := "ok"
			if duplicate {
				result = "duplicate"
			}
			p.consumed.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
			return nil
		}
		reason = "processing_error"
	}
	span.RecordError(err)
	span.SetStatus(codes.Error, "command processing failed")
	spanContext := span.SpanContext()
	if spanContext.IsValid() {
		p.logger.ErrorContext(ctx, "send command to DLQ", "topic", record.Topic, "partition", record.Partition, "offset", record.Offset, "error", err, "trace_id", spanContext.TraceID().String(), "span_id", spanContext.SpanID().String())
	} else {
		p.logger.ErrorContext(ctx, "send command to DLQ", "topic", record.Topic, "partition", record.Partition, "offset", record.Offset, "error", err)
	}
	headers := append([]kgo.RecordHeader(nil), record.Headers...)
	headers = append(headers,
		kgo.RecordHeader{Key: "dlq.reason", Value: []byte(reason)},
		kgo.RecordHeader{Key: "dlq.error", Value: []byte(err.Error())},
		kgo.RecordHeader{Key: "dlq.original_topic", Value: []byte(record.Topic)},
		kgo.RecordHeader{Key: "dlq.original_partition", Value: []byte(strconv.FormatInt(int64(record.Partition), 10))},
		kgo.RecordHeader{Key: "dlq.original_offset", Value: []byte(strconv.FormatInt(record.Offset, 10))},
		kgo.RecordHeader{Key: "dlq.occurred_at", Value: []byte(time.Now().UTC().Format(time.RFC3339Nano))},
	)
	dlqRecord := &kgo.Record{Topic: p.dlqTopic, Key: record.Key, Value: record.Value, Headers: headers}
	publishCtx, cancel := context.WithTimeout(ctx, p.publishTimeout)
	defer cancel()
	started := time.Now()
	sendErr := p.dlq.ProduceSync(publishCtx, dlqRecord).FirstErr()
	p.publishDuration.Record(ctx, time.Since(started).Seconds(), metric.WithAttributes(attribute.String("messaging.destination.name", p.dlqTopic)))
	if sendErr != nil {
		span.RecordError(sendErr)
		return fmt.Errorf("publish to DLQ: %w", sendErr)
	}
	p.consumed.Add(ctx, 1, metric.WithAttributes(attribute.String("result", "dlq")))
	return nil
}
