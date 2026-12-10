package tripcommands

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/metric"
)

// LagMonitor измеряет отставание всей consumer-группы в заданном топике
type LagMonitor struct{ client *kgo.Client }

// NewLagMonitor регистрирует gauge, который запрашивает offset у брокера
func NewLagMonitor(brokers []string, group, topic string, timeout time.Duration, meter metric.Meter, logger *slog.Logger) (*LagMonitor, error) {
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	if err != nil {
		return nil, fmt.Errorf("create lag client: %w", err)
	}
	admin := kadm.NewClient(client)
	_, err = meter.Int64ObservableGauge("tripgo.consumer.lag", metric.WithDescription("Consumer group lag"), metric.WithInt64Callback(func(ctx context.Context, observer metric.Int64Observer) error {
		queryCtx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		groups, err := admin.Lag(queryCtx, group)
		if err != nil {
			logger.WarnContext(ctx, "read consumer lag", "error", err)
			return nil
		}
		lag, err := topicLag(groups, group, topic)
		if err != nil {
			logger.WarnContext(ctx, "read consumer lag", "error", err)
			return nil
		}
		observer.Observe(lag)
		return nil
	}))
	if err != nil {
		client.Close()
		return nil, fmt.Errorf("register consumer lag: %w", err)
	}
	return &LagMonitor{client: client}, nil
}

func topicLag(groups kadm.DescribedGroupLags, group, topic string) (int64, error) {
	info, ok := groups[group]
	if !ok {
		return 0, fmt.Errorf("consumer group not found: %s", group)
	}
	if err := info.Error(); err != nil {
		return 0, fmt.Errorf("read group: %w", err)
	}
	partitions, ok := info.Lag[topic]
	if !ok || len(partitions) == 0 {
		return 0, fmt.Errorf("lag unavailable for topic %s", topic)
	}
	var total int64
	for partition, entry := range partitions {
		if entry.Err != nil || entry.Lag < 0 {
			return 0, fmt.Errorf("lag unavailable for partition %d: %v", partition, entry.Err)
		}
		total += entry.Lag
	}
	return total, nil
}

// Close закрывает соединение с брокером
func (m *LagMonitor) Close() { m.client.Close() }
