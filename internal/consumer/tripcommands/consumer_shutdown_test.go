package tripcommands

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"go.uber.org/goleak"
	"go.uber.org/mock/gomock"
)

func TestConsumerStopWaitsForActiveBatch(t *testing.T) {
	defer goleak.VerifyNone(t)
	consumer, pollContext, started, release := consumerWithBlockedBatch(t)
	consumer.Start(context.Background())
	waitForSignal(t, started)
	stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	stopped := make(chan error, 1)
	go func() { stopped <- consumer.Stop(stopCtx) }()
	select {
	case ctx := <-pollContext:
		waitForSignal(t, ctx.Done())
	case <-time.After(5 * time.Second):
		t.Fatal("poll did not start")
	}
	select {
	case err := <-stopped:
		t.Fatalf("consumer stopped before batch finished: %v", err)
	default:
	}
	close(release)
	select {
	case err := <-stopped:
		if err != nil {
			t.Fatalf("stop consumer: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("consumer did not stop")
	}
}

func TestConsumerStopCancelsBatchOnDeadline(t *testing.T) {
	defer goleak.VerifyNone(t)
	consumer, pollContext, started, _ := consumerWithBlockedBatch(t)
	consumer.Start(context.Background())
	waitForSignal(t, started)
	stopCtx, cancel := context.WithCancel(context.Background())
	stopped := make(chan error, 1)
	go func() { stopped <- consumer.Stop(stopCtx) }()
	select {
	case ctx := <-pollContext:
		waitForSignal(t, ctx.Done())
	case <-time.After(5 * time.Second):
		t.Fatal("poll did not start")
	}
	cancel()
	select {
	case err := <-stopped:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("stop error = %v, want canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("consumer stop did not return")
	}
	select {
	case err := <-consumer.done:
		if err != nil {
			t.Fatalf("consumer exited with error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("consumer goroutine did not finish")
	}
}

func consumerWithBlockedBatch(t *testing.T) (*Consumer, <-chan context.Context, <-chan struct{}, chan struct{}) {
	t.Helper()
	ctrl := gomock.NewController(t)
	poller := NewMockpollClient(ctrl)
	batch := NewMockbatchHandler(ctrl)
	pollContext := make(chan context.Context, 1)
	started := make(chan struct{})
	release := make(chan struct{})
	record := &kgo.Record{Topic: testCommandsTopic}
	fetches := kgo.Fetches{{Topics: []kgo.FetchTopic{{Topic: record.Topic, Partitions: []kgo.FetchPartition{{Records: []*kgo.Record{record}}}}}}}
	poller.EXPECT().PollRecords(gomock.Any(), 1).DoAndReturn(func(ctx context.Context, _ int) kgo.Fetches {
		pollContext <- ctx
		return fetches
	})
	poller.EXPECT().AllowRebalance()
	batch.EXPECT().Process(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, _ []*kgo.Record) error {
		close(started)
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	runner, err := NewRunner(poller, batch, 1, logger)
	if err != nil {
		t.Fatal(err)
	}
	client, err := kgo.NewClient(kgo.SeedBrokers("127.0.0.1:1"))
	if err != nil {
		t.Fatal(err)
	}
	return &Consumer{client: client, runner: runner, logger: logger}, pollContext, started, release
}

func waitForSignal(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for signal")
	}
}
