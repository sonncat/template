//go:build integration

package tripcommands_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/metric/noop"

	"github.com/sonncat/template/internal/consumer/tripcommands"
	"github.com/sonncat/template/internal/infra/postgres/transaction"
	"github.com/sonncat/template/internal/repository/trip"
	"github.com/sonncat/template/internal/service/tripcommand"
	createtrip "github.com/sonncat/template/internal/usecase/trip/create"
)

func TestKafkaCommandCreatesTripIntegration(t *testing.T) {
	brokers, databaseURL := os.Getenv("BROKER_BROKERS"), os.Getenv("DATABASE_URL")
	topic, dlq, group := os.Getenv("TRIP_COMMANDS_TOPIC"), os.Getenv("TRIP_COMMANDS_DLQ_TOPIC"), os.Getenv("CONSUMER_GROUP")
	if brokers == "" || databaseURL == "" || topic == "" || dlq == "" || group == "" {
		t.Fatal("Kafka and database configuration is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	client, err := kgo.NewClient(kgo.SeedBrokers(strings.Split(brokers, ",")...))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	tx := txmanager.NewPgxTxManager(pool)
	executor := tripcommand.New(tx, repository.NewCommandsRepository(pool), createtrip.New(repository.NewTripsRepository(pool), tx), nil)
	consumer, err := tripcommands.NewConsumer(strings.Split(brokers, ","), topic, group, dlq, 2, 20, 3*time.Second, 3*time.Second, time.Second, executor, noop.NewMeterProvider().Meter("test"), slog.New(slog.NewJSONHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	consumer.Start(ctx)
	defer func() {
		stopCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if err := consumer.Stop(stopCtx); err != nil {
			t.Errorf("stop consumer: %v", err)
		}
	}()
	commandID, userID, driverID := uuid.New(), uuid.New(), uuid.New()
	message, err := json.Marshal(map[string]any{
		"command_id": commandID, "user_id": userID, "driver_id": driverID,
		"start_point": map[string]float64{"latitude": 0, "longitude": 0},
		"end_point":   map[string]float64{"latitude": 1, "longitude": 1},
		"price":       100, "issued_at": time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	record := &kgo.Record{Topic: topic, Key: []byte(driverID.String()), Value: message, Headers: []kgo.RecordHeader{{Key: "content-type", Value: []byte("application/json")}}}
	if err := client.ProduceSync(ctx, record).FirstErr(); err != nil {
		t.Fatalf("publish command: %v", err)
	}
	t.Logf("test command_id=%s user_id=%s partition=%d offset=%d", commandID, userID, record.Partition, record.Offset)
	admin := kadm.NewClient(client)
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		var count int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM processed_commands pc JOIN trips t ON t.id = pc.trip_id WHERE pc.command_id = $1 AND t.user_id = $2 AND t.driver_id = $3", commandID, userID, driverID).Scan(&count); err != nil {
			t.Fatal(err)
		}
		offsets, offsetErr := admin.FetchOffsets(ctx, group)
		offset, ok := offsets.Lookup(topic, record.Partition)
		if count == 1 && offsetErr == nil && ok && offset.Err == nil && offset.At > record.Offset {
			cleanupCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
			defer stop()
			if _, err := pool.Exec(cleanupCtx, "DELETE FROM trips WHERE user_id = $1", userID); err != nil {
				t.Fatalf("cleanup test trip %s: %v", userID, err)
			}
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("command not processed and committed; command_id=%s user_id=%s", commandID, userID)
		case <-ticker.C:
		}
	}
}
