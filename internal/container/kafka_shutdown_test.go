package container

import (
	"context"
	"testing"
	"time"

	"go.uber.org/mock/gomock"
)

func TestCloseStopsKafkaProducer(t *testing.T) {
	ctrl := gomock.NewController(t)

	workers := NewMockpositionWorkers(ctrl)
	push := NewMockpushCloser(ctrl)
	producer := NewMockpushCloser(ctrl)
	telemetry := NewMocktelemetryProviders(ctrl)
	pool := NewMockdatabasePool(ctrl)

	scannerDone := make(chan struct{})

	app := &Container{
		scannerCancel: func() {
			close(scannerDone)
		},
		scannerDone:   scannerDone,
		workers:       workers,
		pushClient:    push,
		eventProducer: producer,
		telemetry:     telemetry,
		pool:          pool,
	}

	gomock.InOrder(
		workers.EXPECT().Stop(gomock.Any()).Return(nil),
		push.EXPECT().Close(),
		producer.EXPECT().Close(),
		telemetry.EXPECT().Shutdown(gomock.Any()).Return(nil),
		pool.EXPECT().Close(),
	)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := app.Close(ctx); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
}
