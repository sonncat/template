package config

import (
	"os"
	"strings"
	"testing"
	"time"
)

func setValidEnvironment(t *testing.T) {
	t.Helper()

	values := map[string]string{
		"HTTP_ADDR":                   ":8080",
		"GRPC_ADDR":                   ":9091",
		"GRPC_REQUEST_TIMEOUT":        "9s",
		"LOG_LEVEL":                   "info",
		"SHUTDOWN_TIMEOUT":            "10s",
		"HTTP_READ_TIMEOUT":           "5s",
		"HTTP_READ_HEADER_TIMEOUT":    "2s",
		"HTTP_WRITE_TIMEOUT":          "10s",
		"HTTP_IDLE_TIMEOUT":           "60s",
		"DATABASE_URL":                "postgres://example",
		"DATABASE_MAX_CONNS":          "10",
		"DATABASE_MIN_CONNS":          "2",
		"DATABASE_MAX_CONN_LIFETIME":  "30m",
		"DATABASE_CONNECT_TIMEOUT":    "5s",
		"DATABASE_QUERY_TIMEOUT":      "3s",
		"POSITION_CHECK_INTERVAL":     "30s",
		"POSITION_STALE_AFTER":        "60s",
		"POSITION_WORKERS":            "4",
		"POSITION_QUEUE_SIZE":         "100",
		"PUSH_GRPC_ADDR":              "localhost:24905",
		"PUSH_REQUEST_TIMEOUT":        "1s",
		"BROKER_BROKERS":              "localhost:24092",
		"TRIP_EVENTS_TOPIC":           "trip.events.v1",
		"TRIP_COMMANDS_TOPIC":         "trip.commands.v1",
		"TRIP_COMMANDS_DLQ_TOPIC":     "trip.commands.v1.dlq",
		"CONSUMER_GROUP":              "trip-service",
		"CONSUMER_WORKERS":            "4",
		"CONSUMER_RECONNECT_INTERVAL": "1s",
		"CONSUMER_BATCH_SIZE":         "100",
		"BROKER_PUBLISH_TIMEOUT":      "3s",
	}

	for key, value := range values {
		t.Setenv(key, value)
	}
}

func TestLoadHTTPTimeouts(t *testing.T) {
	setValidEnvironment(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}

	if cfg.HTTPReadTimeout != 5*time.Second {
		t.Errorf("read timeout = %v, want 5s", cfg.HTTPReadTimeout)
	}
	if cfg.HTTPHeaderTimeout != 2*time.Second {
		t.Errorf("header timeout = %v, want 2s", cfg.HTTPHeaderTimeout)
	}
	if cfg.HTTPWriteTimeout != 10*time.Second {
		t.Errorf("write timeout = %v, want 10s", cfg.HTTPWriteTimeout)
	}
	if cfg.HTTPIdleTimeout != 60*time.Second {
		t.Errorf("idle timeout = %v, want 60s", cfg.HTTPIdleTimeout)
	}
}

func TestLoadRejectsMissingHTTPTimeout(t *testing.T) {
	setValidEnvironment(t)
	t.Setenv("HTTP_READ_TIMEOUT", "")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "HTTP_READ_TIMEOUT") {
		t.Fatalf("Load() error = %v, want missing HTTP_READ_TIMEOUT", err)
	}
}

func TestLoadRejectsInvalidHTTPTimeout(t *testing.T) {
	setValidEnvironment(t)
	t.Setenv("HTTP_READ_TIMEOUT", "-1s")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "HTTP_READ_TIMEOUT") {
		t.Fatalf("Load() error = %v, want invalid HTTP_READ_TIMEOUT", err)
	}
}

func TestLoadPositionDefaults(t *testing.T) {
	setValidEnvironment(t)

	keys := []string{
		"POSITION_CHECK_INTERVAL",
		"POSITION_STALE_AFTER",
		"POSITION_WORKERS",
		"POSITION_QUEUE_SIZE",
		"PUSH_REQUEST_TIMEOUT",
	}

	for _, key := range keys {
		if err := os.Unsetenv(key); err != nil {
			t.Fatalf("unset %s: %v", key, err)
		}
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.PositionCheckInterval != 30*time.Second {
		t.Errorf("check interval = %v, want 30s", cfg.PositionCheckInterval)
	}
	if cfg.PositionStaleAfter != 60*time.Second {
		t.Errorf("stale after = %v, want 60s", cfg.PositionStaleAfter)
	}
	if cfg.PositionWorkers != 4 {
		t.Errorf("workers = %d, want 4", cfg.PositionWorkers)
	}
	if cfg.PositionQueueSize != 100 {
		t.Errorf("queue size = %d, want 100", cfg.PositionQueueSize)
	}
	if cfg.PushRequestTimeout != time.Second {
		t.Errorf("push timeout = %v, want 1s", cfg.PushRequestTimeout)
	}
}

func TestLoadGRPCAddress(t *testing.T) {
	setValidEnvironment(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.GRPCAddr != ":9091" {
		t.Errorf("GRPC address = %q, want :9091", cfg.GRPCAddr)
	}
}

func TestLoadRejectsMissingGRPCAddress(t *testing.T) {
	setValidEnvironment(t)
	t.Setenv("GRPC_ADDR", "")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "GRPC_ADDR") {
		t.Fatalf("Load() error = %v, want missing GRPC_ADDR", err)
	}
}

func TestLoadPushGRPCAddress(t *testing.T) {
	setValidEnvironment(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.PushGRPCAddr != "localhost:24905" {
		t.Errorf("push gRPC address = %q, want localhost:24905", cfg.PushGRPCAddr)
	}
}

func TestLoadRejectsMissingPushGRPCAddress(t *testing.T) {
	setValidEnvironment(t)
	t.Setenv("PUSH_GRPC_ADDR", "")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "PUSH_GRPC_ADDR") {
		t.Fatalf("Load() error = %v, want missing PUSH_GRPC_ADDR", err)
	}
}

func TestLoadKafkaSettings(t *testing.T) {
	setValidEnvironment(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if len(cfg.BrokerBrokers) != 1 || cfg.BrokerBrokers[0] != "localhost:24092" {
		t.Errorf("brokers = %v, want localhost:24092", cfg.BrokerBrokers)
	}
	if cfg.TripEventsTopic != "trip.events.v1" {
		t.Errorf("topic = %q, want trip.events.v1", cfg.TripEventsTopic)
	}
	if cfg.BrokerPublishTimeout != 3*time.Second {
		t.Errorf("publish timeout = %v, want 3s", cfg.BrokerPublishTimeout)
	}
}

func TestLoadRejectsEmptyKafkaBroker(t *testing.T) {
	setValidEnvironment(t)
	t.Setenv("BROKER_BROKERS", "localhost:24092, ")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "BROKER_BROKERS") {
		t.Fatalf("Load() error = %v, want invalid BROKER_BROKERS", err)
	}
}

func TestLoadRejectsMissingGRPCRequestTimeout(t *testing.T) {
	setValidEnvironment(t)
	t.Setenv("GRPC_REQUEST_TIMEOUT", "")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "GRPC_REQUEST_TIMEOUT") {
		t.Fatalf("Load() error = %v, want missing GRPC_REQUEST_TIMEOUT", err)
	}
}
