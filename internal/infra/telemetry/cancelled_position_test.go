package telemetry

import (
	"context"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func TestCancelledPositionRequestDoesNotRecordPushDuration(t *testing.T) {
	ctx := context.Background()
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	defer func() { _ = provider.Shutdown(ctx) }()
	metrics, err := NewPositionMetrics(provider.Meter("test"), func() int64 { return 0 }, func() int64 { return 0 })
	if err != nil {
		t.Fatal(err)
	}
	metrics.PositionRequest(ctx, positionRequestCancelled, 0)
	metrics.PositionRequest(ctx, "success", time.Second)
	var result metricdata.ResourceMetrics
	if err := reader.Collect(ctx, &result); err != nil {
		t.Fatal(err)
	}
	foundCancelled, foundDuration := false, false
	for _, scope := range result.ScopeMetrics {
		for _, instrument := range scope.Metrics {
			switch instrument.Name {
			case "tripgo.position_requests":
				sum, ok := instrument.Data.(metricdata.Sum[int64])
				if !ok {
					t.Fatalf("unexpected counter type: %T", instrument.Data)
				}
				for _, point := range sum.DataPoints {
					value, ok := point.Attributes.Value(attribute.Key("result"))
					if ok && value.AsString() == positionRequestCancelled && point.Value == 1 {
						foundCancelled = true
					}
				}
			case "tripgo.position_requests.duration":
				histogram, ok := instrument.Data.(metricdata.Histogram[float64])
				if !ok || len(histogram.DataPoints) != 1 {
					t.Fatalf("unexpected duration histogram: %+v", instrument.Data)
				}
				point := histogram.DataPoints[0]
				value, ok := point.Attributes.Value(attribute.Key("result"))
				if !ok || value.AsString() != "success" || point.Count != 1 {
					t.Fatalf("unexpected duration point: %+v", point)
				}
				foundDuration = true
			}
		}
	}
	if !foundCancelled || !foundDuration {
		t.Fatalf("cancelled counter found = %v, duration found = %v", foundCancelled, foundDuration)
	}
}
