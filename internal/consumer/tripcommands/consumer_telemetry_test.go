package tripcommands

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.uber.org/mock/gomock"
)

const testDLQTopic = "trip.commands.v1.dlq"

func TestDLQTelemetry(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "failure"}[fail], func(t *testing.T) {
			ctx := context.Background()
			reader := sdkmetric.NewManualReader()
			meterProvider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
			defer func() { _ = meterProvider.Shutdown(ctx) }()
			traceProvider := sdktrace.NewTracerProvider()
			defer func() { _ = traceProvider.Shutdown(ctx) }()
			ctrl := gomock.NewController(t)
			sender := NewMockdlqSender(ctrl)
			var sendErr error
			if fail {
				sendErr = errors.New("broker unavailable")
			}
			sender.EXPECT().ProduceSync(gomock.Any(), gomock.Any()).Return(kgo.ProduceResults{{Err: sendErr}})
			var logs bytes.Buffer
			processor, err := NewProcessor(NewMockcommandExecutor(ctrl), sender, testDLQTopic, time.Second, time.Second, meterProvider.Meter("test"), slog.New(slog.NewJSONHandler(&logs, nil)), traceProvider.Tracer("test"))
			if err != nil {
				t.Fatal(err)
			}
			err = processor.Handle(ctx, &kgo.Record{Topic: testCommandsTopic, Value: []byte("bad json")})
			if !errors.Is(err, sendErr) {
				t.Fatalf("Handle error = %v, want %v", err, sendErr)
			}
			var logEntry map[string]any
			if err := json.Unmarshal(logs.Bytes(), &logEntry); err != nil {
				t.Fatal(err)
			}
			if logEntry["trace_id"] == "" || logEntry["trace_id"] == nil || logEntry["span_id"] == "" || logEntry["span_id"] == nil {
				t.Fatalf("missing trace context in log: %v", logEntry)
			}
			var result metricdata.ResourceMetrics
			if err := reader.Collect(ctx, &result); err != nil {
				t.Fatal(err)
			}
			found := false
			for _, scope := range result.ScopeMetrics {
				for _, m := range scope.Metrics {
					if m.Name != "messaging.publish.duration" {
						continue
					}
					histogram, ok := m.Data.(metricdata.Histogram[float64])
					if !ok || len(histogram.DataPoints) != 1 {
						t.Fatalf("unexpected histogram: %+v", m.Data)
					}
					point := histogram.DataPoints[0]
					destination, ok := point.Attributes.Value(attribute.Key("messaging.destination.name"))
					if !ok || destination.AsString() != testDLQTopic || point.Count != 1 {
						t.Fatalf("unexpected histogram point: %+v", point)
					}
					found = true
				}
			}
			if !found {
				t.Fatal("DLQ publish duration missing")
			}
		})
	}
}
