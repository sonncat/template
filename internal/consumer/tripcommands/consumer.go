package tripcommands

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

// Consumer управляет Kafka-клиентом и циклом обработки команд
type Consumer struct {
	client         *kgo.Client
	runner         *Runner
	logger         *slog.Logger
	pollCancel     context.CancelFunc
	workCancel     context.CancelFunc
	done           chan error
	reconnectDelay time.Duration
	newSession     func() (*kgo.Client, *Runner, error)
}

// NewConsumer создаёт клиент с ручным подтверждением offset
func NewConsumer(brokers []string, topic, group, dlqTopic string, workers, batchSize int, processTimeout, publishTimeout, reconnectDelay time.Duration, executor commandExecutor, meter metric.Meter, logger *slog.Logger, tracers ...trace.Tracer) (*Consumer, error) {
	if reconnectDelay <= 0 {
		return nil, fmt.Errorf("reconnect delay must be positive")
	}
	newSession := func() (*kgo.Client, *Runner, error) {
		client, err := kgo.NewClient(kgo.SeedBrokers(brokers...), kgo.ConsumerGroup(group), kgo.ConsumeTopics(topic), kgo.DisableAutoCommit(), kgo.BlockRebalanceOnPoll(), kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()))
		if err != nil {
			return nil, nil, fmt.Errorf("create commands consumer: %w", err)
		}
		processor, err := NewProcessor(executor, client, dlqTopic, processTimeout, publishTimeout, meter, logger, tracers...)
		if err != nil {
			client.Close()
			return nil, nil, err
		}
		batch, err := NewBatchProcessor(processor, client, workers, publishTimeout)
		if err != nil {
			client.Close()
			return nil, nil, err
		}
		runner, err := NewRunner(client, batch, batchSize, logger)
		if err != nil {
			client.Close()
			return nil, nil, err
		}
		return client, runner, nil
	}
	client, runner, err := newSession()
	if err != nil {
		return nil, err
	}
	return &Consumer{client: client, runner: runner, logger: logger, reconnectDelay: reconnectDelay, newSession: newSession}, nil
}

// Start запускает обработку команд
func (c *Consumer) Start(ctx context.Context) {
	pollCtx, pollCancel := context.WithCancel(ctx)
	workCtx, workCancel := context.WithCancel(ctx)
	c.pollCancel, c.workCancel = pollCancel, workCancel
	c.done = make(chan error, 1)
	go func() {
		client, runner := c.client, c.runner
		for {
			err := runner.Run(pollCtx, workCtx)
			client.Close()
			if pollCtx.Err() != nil {
				c.done <- nil
				return
			}
			if err == nil {
				c.done <- nil
				return
			}
			c.logger.Error("trip commands consumer failed; reconnecting", "error", err)
			timer := time.NewTimer(c.reconnectDelay)
			select {
			case <-pollCtx.Done():
				timer.Stop()
				c.done <- nil
				return
			case <-timer.C:
			}
			client, runner, err = c.newSession()
			if err != nil {
				c.done <- fmt.Errorf("recreate commands consumer: %w", err)
				return
			}
		}
	}()
}

// Stop прекращает чтение и ожидает обработки полученного пакета
func (c *Consumer) Stop(ctx context.Context) error {
	c.pollCancel()
	select {
	case err := <-c.done:
		c.workCancel()
		return err
	case <-ctx.Done():
		c.workCancel()
		return fmt.Errorf("stop commands consumer: %w", ctx.Err())
	}
}
