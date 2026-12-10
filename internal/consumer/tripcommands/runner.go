package tripcommands

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/twmb/franz-go/pkg/kgo"
)

//go:generate go tool mockgen -source=runner.go -destination=runner_mocks_test.go -package=tripcommands

type pollClient interface {
	PollRecords(ctx context.Context, maxRecords int) kgo.Fetches
	AllowRebalance()
}

type batchHandler interface {
	Process(ctx context.Context, records []*kgo.Record) error
}

// Runner читает команды и передаёт их обработчику пакетов
type Runner struct {
	client     pollClient
	batch      batchHandler
	maxRecords int
	logger     *slog.Logger
}

// NewRunner создаёт цикл чтения Kafka
func NewRunner(client pollClient, batch batchHandler, maxRecords int, logger *slog.Logger) (*Runner, error) {
	if maxRecords < 1 {
		return nil, fmt.Errorf("max records must be positive")
	}
	return &Runner{client: client, batch: batch, maxRecords: maxRecords, logger: logger}, nil
}

// Run останавливает чтение по pollCtx и дорабатывает полученный пакет с workCtx
func (r *Runner) Run(pollCtx, workCtx context.Context) error {
	r.logger.Info("trip commands consumer started")
	defer r.logger.Info("trip commands consumer stopped")
	for {
		fetches := r.client.PollRecords(pollCtx, r.maxRecords)
		for _, fetchErr := range fetches.Errors() {
			if pollCtx.Err() == nil {
				r.logger.Error("fetch Kafka records", "topic", fetchErr.Topic, "partition", fetchErr.Partition, "error", fetchErr.Err)
			}
		}
		records := fetches.Records()
		if len(records) > 0 {
			err := r.batch.Process(workCtx, records)
			r.client.AllowRebalance()
			if err != nil {
				return fmt.Errorf("process Kafka batch: %w", err)
			}
		} else {
			r.client.AllowRebalance()
		}
		if pollCtx.Err() != nil {
			return nil
		}
	}
}
