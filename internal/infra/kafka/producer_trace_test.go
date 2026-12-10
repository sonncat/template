package kafka

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/mock/gomock"

	"github.com/sonncat/template/internal/model"
)

func TestPublishPropagatesTraceContext(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	defer func() { _ = provider.Shutdown(context.Background()) }()
	ctx, parent := provider.Tracer("test").Start(context.Background(), "request")
	defer parent.End()
	var propagated trace.SpanContext
	sender := NewMockrecordProducer(gomock.NewController(t))
	sender.EXPECT().ProduceSync(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, records ...*kgo.Record) kgo.ProduceResults {
		carrier := propagation.MapCarrier{}
		for _, header := range records[0].Headers {
			carrier[header.Key] = string(header.Value)
		}
		propagated = trace.SpanContextFromContext(propagation.TraceContext{}.Extract(context.Background(), carrier))
		return kgo.ProduceResults{{Record: records[0]}}
	})
	finished := time.Now()
	producer := &Producer{sender: sender, topic: testEventsTopic, timeout: time.Second, tracer: provider.Tracer("test")}
	if err := producer.PublishCompleted(ctx, &model.Trip{ID: uuid.New(), FinishedAt: &finished}); err != nil {
		t.Fatal(err)
	}
	spans := recorder.Ended()
	if len(spans) != 1 || spans[0].SpanKind() != trace.SpanKindProducer || spans[0].Parent().SpanID() != parent.SpanContext().SpanID() {
		t.Fatalf("unexpected producer spans: %v", spans)
	}
	if !propagated.IsValid() || propagated.SpanID() != spans[0].SpanContext().SpanID() || propagated.TraceID() != parent.SpanContext().TraceID() {
		t.Fatalf("unexpected propagated context: %v", propagated)
	}
}
