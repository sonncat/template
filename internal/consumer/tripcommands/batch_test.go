package tripcommands

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"go.uber.org/mock/gomock"
)

const testCommandsTopic = "commands"

func TestBatchCommitsOnlyAfterHandling(t *testing.T) {
	ctrl := gomock.NewController(t)
	handler := NewMockrecordHandler(ctrl)
	committer := NewMockoffsetCommitter(ctrl)
	a := &kgo.Record{Topic: testCommandsTopic, Partition: 1, Offset: 3}
	b := &kgo.Record{Topic: testCommandsTopic, Partition: 1, Offset: 4}
	gomock.InOrder(handler.EXPECT().Handle(gomock.Any(), a).Return(nil), committer.EXPECT().CommitRecords(gomock.Any(), a).Return(nil), handler.EXPECT().Handle(gomock.Any(), b).Return(nil), committer.EXPECT().CommitRecords(gomock.Any(), b).Return(nil))
	processor, err := NewBatchProcessor(handler, committer, 2, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err := processor.Process(context.Background(), []*kgo.Record{a, b}); err != nil {
		t.Fatal(err)
	}
}

func TestBatchStopsPartitionAfterFailure(t *testing.T) {
	ctrl := gomock.NewController(t)
	handler := NewMockrecordHandler(ctrl)
	committer := NewMockoffsetCommitter(ctrl)
	a := &kgo.Record{Topic: testCommandsTopic, Partition: 1, Offset: 3}
	b := &kgo.Record{Topic: testCommandsTopic, Partition: 1, Offset: 4}
	want := errors.New("DLQ unavailable")
	handler.EXPECT().Handle(gomock.Any(), a).Return(want)
	processor, err := NewBatchProcessor(handler, committer, 2, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err := processor.Process(context.Background(), []*kgo.Record{a, b}); !errors.Is(err, want) {
		t.Errorf("error = %v, want %v", err, want)
	}
}

func TestBatchProcessesPartitionsIndependently(t *testing.T) {
	ctrl := gomock.NewController(t)
	handler := NewMockrecordHandler(ctrl)
	committer := NewMockoffsetCommitter(ctrl)
	first := &kgo.Record{Topic: testCommandsTopic, Partition: 0, Offset: 0}
	second := &kgo.Record{Topic: testCommandsTopic, Partition: 1, Offset: 0}
	firstStarted := make(chan struct{})
	secondStarted := make(chan struct{})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	handler.EXPECT().Handle(gomock.Any(), first).DoAndReturn(func(ctx context.Context, _ *kgo.Record) error {
		close(firstStarted)
		select {
		case <-secondStarted:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	handler.EXPECT().Handle(gomock.Any(), second).DoAndReturn(func(ctx context.Context, _ *kgo.Record) error {
		close(secondStarted)
		select {
		case <-firstStarted:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	committer.EXPECT().CommitRecords(gomock.Any(), first).Return(nil)
	committer.EXPECT().CommitRecords(gomock.Any(), second).Return(nil)
	processor, err := NewBatchProcessor(handler, committer, 2, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err := processor.Process(ctx, []*kgo.Record{first, second}); err != nil {
		t.Fatal(err)
	}
}

func TestBatchStopsPartitionOnCommitFailure(t *testing.T) {
	ctrl := gomock.NewController(t)
	handler := NewMockrecordHandler(ctrl)
	committer := NewMockoffsetCommitter(ctrl)
	first := &kgo.Record{Topic: testCommandsTopic, Partition: 0, Offset: 1}
	second := &kgo.Record{Topic: testCommandsTopic, Partition: 0, Offset: 2}
	want := errors.New("commit failed")
	handler.EXPECT().Handle(gomock.Any(), first).Return(nil)
	committer.EXPECT().CommitRecords(gomock.Any(), first).Return(want)
	processor, err := NewBatchProcessor(handler, committer, 2, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err := processor.Process(context.Background(), []*kgo.Record{first, second}); !errors.Is(err, want) {
		t.Errorf("error = %v, want %v", err, want)
	}
}
