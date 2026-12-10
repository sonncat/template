package tripcommands

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

//go:generate go tool mockgen -source=batch.go -destination=batch_mocks_test.go -package=tripcommands

type recordHandler interface {
	Handle(ctx context.Context, record *kgo.Record) error
}
type offsetCommitter interface {
	CommitRecords(ctx context.Context, records ...*kgo.Record) error
}

// BatchProcessor обрабатывает партиции параллельно, сохраняя порядок внутри каждой
type BatchProcessor struct {
	handler       recordHandler
	committer     offsetCommitter
	parallelism   int
	commitTimeout time.Duration
	commitMu      sync.Mutex
}

// NewBatchProcessor создаёт обработчик пакета
func NewBatchProcessor(handler recordHandler, committer offsetCommitter, parallelism int, commitTimeout time.Duration) (*BatchProcessor, error) {
	if parallelism < 1 || commitTimeout <= 0 {
		return nil, fmt.Errorf("parallelism and commit timeout must be positive")
	}
	return &BatchProcessor{handler: handler, committer: committer, parallelism: parallelism, commitTimeout: commitTimeout}, nil
}

type partitionKey struct {
	topic     string
	partition int32
}

// Process обрабатывает сообщения каждой партиции по порядку
func (p *BatchProcessor) Process(ctx context.Context, records []*kgo.Record) error {
	partitions := make(map[partitionKey][]*kgo.Record)
	for _, record := range records {
		if record == nil {
			return fmt.Errorf("nil Kafka record")
		}
		key := partitionKey{record.Topic, record.Partition}
		partitions[key] = append(partitions[key], record)
	}
	sem := make(chan struct{}, p.parallelism)
	var wg sync.WaitGroup
	var errorMu sync.Mutex
	var result error
	for key, partition := range partitions {
		wg.Add(1)
		go func(records []*kgo.Record) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				errorMu.Lock()
				result = errors.Join(result, ctx.Err())
				errorMu.Unlock()
				return
			}
			defer func() { <-sem }()
			for _, record := range records {
				if err := p.handler.Handle(ctx, record); err != nil {
					errorMu.Lock()
					result = errors.Join(result, fmt.Errorf("handle topic %s partition %d offset %d: %w", key.topic, key.partition, record.Offset, err))
					errorMu.Unlock()
					return
				}
				p.commitMu.Lock()
				commitCtx, cancel := context.WithTimeout(ctx, p.commitTimeout)
				err := p.committer.CommitRecords(commitCtx, record)
				cancel()
				p.commitMu.Unlock()
				if err != nil {
					errorMu.Lock()
					result = errors.Join(result, fmt.Errorf("commit topic %s partition %d offset %d: %w", key.topic, key.partition, record.Offset, err))
					errorMu.Unlock()
					return
				}
			}
		}(partition)
	}
	wg.Wait()
	return result
}
