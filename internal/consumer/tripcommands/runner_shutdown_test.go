package tripcommands

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"go.uber.org/goleak"
	"go.uber.org/mock/gomock"
)

func TestRunnerFinishesActiveBatchAfterPollingStops(t *testing.T) {
	defer goleak.VerifyNone(t)
	ctrl := gomock.NewController(t)
	client := NewMockpollClient(ctrl)
	batch := NewMockbatchHandler(ctrl)
	pollCtx, stopPoll := context.WithCancel(context.Background())
	defer stopPoll()
	workCtx, stopWork := context.WithCancel(context.Background())
	defer stopWork()
	started := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	record := &kgo.Record{Topic: testCommandsTopic}
	fetches := kgo.Fetches{{Topics: []kgo.FetchTopic{{Topic: record.Topic, Partitions: []kgo.FetchPartition{{Records: []*kgo.Record{record}}}}}}}
	client.EXPECT().PollRecords(gomock.Any(), 1).Return(fetches)
	client.EXPECT().AllowRebalance()
	batch.EXPECT().Process(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, _ []*kgo.Record) error {
		close(started)
		select {
		case <-release:
			return ctx.Err()
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	runner, err := NewRunner(client, batch, 1, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	go func() { done <- runner.Run(pollCtx, workCtx) }()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("batch did not start")
	}
	stopPoll()
	select {
	case err := <-done:
		t.Fatalf("runner stopped before active batch finished: %v", err)
	default:
	}
	close(release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("runner returned error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("runner did not stop")
	}
}
