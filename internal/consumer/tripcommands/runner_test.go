package tripcommands

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/twmb/franz-go/pkg/kgo"
	"go.uber.org/mock/gomock"
)

func TestRunnerProcessesBatchBeforeStopping(t *testing.T) {
	ctrl := gomock.NewController(t)
	client := NewMockpollClient(ctrl)
	batch := NewMockbatchHandler(ctrl)
	pollCtx, stop := context.WithCancel(context.Background())
	defer stop()
	record := &kgo.Record{Topic: "trip.commands.v1", Partition: 0, Offset: 1}
	fetches := kgo.Fetches{{Topics: []kgo.FetchTopic{{Topic: record.Topic, Partitions: []kgo.FetchPartition{{Partition: record.Partition, Records: []*kgo.Record{record}}}}}}}
	client.EXPECT().PollRecords(gomock.Any(), 10).DoAndReturn(func(context.Context, int) kgo.Fetches { stop(); return fetches })
	batch.EXPECT().Process(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, records []*kgo.Record) error {
		if ctx.Err() != nil || len(records) != 1 || records[0] != record {
			t.Errorf("unexpected context or records: %v, %v", ctx.Err(), records)
		}
		return nil
	})
	client.EXPECT().AllowRebalance()
	runner, err := NewRunner(client, batch, 10, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if err := runner.Run(pollCtx, context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestRunnerReturnsBatchError(t *testing.T) {
	ctrl := gomock.NewController(t)
	client := NewMockpollClient(ctrl)
	batch := NewMockbatchHandler(ctrl)
	want := errors.New("commit failed")
	fetches := kgo.Fetches{{Topics: []kgo.FetchTopic{{Topic: "commands", Partitions: []kgo.FetchPartition{{Records: []*kgo.Record{{Topic: "commands"}}}}}}}}
	client.EXPECT().PollRecords(gomock.Any(), 10).Return(fetches)
	batch.EXPECT().Process(gomock.Any(), gomock.Any()).Return(want)
	client.EXPECT().AllowRebalance()
	runner, err := NewRunner(client, batch, 10, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if err := runner.Run(context.Background(), context.Background()); !errors.Is(err, want) {
		t.Errorf("error = %v, want %v", err, want)
	}
}
