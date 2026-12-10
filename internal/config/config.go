package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	HTTPAddr           string
	GRPCAddr           string
	GRPCRequestTimeout time.Duration
	HTTPReadTimeout    time.Duration
	HTTPHeaderTimeout  time.Duration
	HTTPWriteTimeout   time.Duration
	HTTPIdleTimeout    time.Duration
	LogLevel           string
	ShutdownTimeout    time.Duration

	PositionCheckInterval     time.Duration
	PositionStaleAfter        time.Duration
	PositionWorkers           int32
	PositionQueueSize         int32
	PushGRPCAddr              string
	PushRequestTimeout        time.Duration
	BrokerBrokers             []string
	TripEventsTopic           string
	BrokerPublishTimeout      time.Duration
	TripCommandsTopic         string
	TripCommandsDLQTopic      string
	ConsumerGroup             string
	ConsumerWorkers           int32
	ConsumerBatchSize         int32
	ConsumerReconnectInterval time.Duration

	DB Database
}

type Database struct {
	URL             string
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
	ConnectTimeout  time.Duration
	QueryTimeout    time.Duration
}

func Load() (*Config, error) {
	cfg := &Config{}

	var err error
	if err := loadKafkaConfig(cfg); err != nil {
		return nil, err
	}

	cfg.HTTPAddr, err = requiredString("HTTP_ADDR")
	if err != nil {
		return nil, err
	}

	cfg.GRPCAddr, err = requiredString("GRPC_ADDR")
	if err != nil {
		return nil, err
	}
	cfg.GRPCRequestTimeout, err = requiredDuration("GRPC_REQUEST_TIMEOUT")
	if err != nil {
		return nil, err
	}

	cfg.LogLevel, err = requiredString("LOG_LEVEL")
	if err != nil {
		return nil, err
	}

	cfg.HTTPReadTimeout, err = requiredDuration("HTTP_READ_TIMEOUT")
	if err != nil {
		return nil, err
	}

	cfg.HTTPHeaderTimeout, err = requiredDuration("HTTP_READ_HEADER_TIMEOUT")
	if err != nil {
		return nil, err
	}

	cfg.HTTPWriteTimeout, err = requiredDuration("HTTP_WRITE_TIMEOUT")
	if err != nil {
		return nil, err
	}

	cfg.HTTPIdleTimeout, err = requiredDuration("HTTP_IDLE_TIMEOUT")
	if err != nil {
		return nil, err
	}

	cfg.ShutdownTimeout, err = requiredDuration("SHUTDOWN_TIMEOUT")
	if err != nil {
		return nil, err
	}

	cfg.DB.URL, err = requiredString("DATABASE_URL")
	if err != nil {
		return nil, err
	}

	cfg.DB.MaxConns, err = requiredInt32("DATABASE_MAX_CONNS")
	if err != nil {
		return nil, err
	}

	cfg.DB.MinConns, err = requiredInt32("DATABASE_MIN_CONNS")
	if err != nil {
		return nil, err
	}

	if cfg.DB.MaxConns < 1 {
		return nil, fmt.Errorf("DATABASE_MAX_CONNS must be at least 1")
	}
	if cfg.DB.MinConns < 0 || cfg.DB.MinConns > cfg.DB.MaxConns {
		return nil, fmt.Errorf("DATABASE_MIN_CONNS must be between 0 and DATABASE_MAX_CONNS")
	}

	cfg.DB.MaxConnLifetime, err = requiredDuration("DATABASE_MAX_CONN_LIFETIME")
	if err != nil {
		return nil, err
	}

	cfg.DB.ConnectTimeout, err = requiredDuration("DATABASE_CONNECT_TIMEOUT")
	if err != nil {
		return nil, err
	}

	cfg.DB.QueryTimeout, err = requiredDuration("DATABASE_QUERY_TIMEOUT")
	if err != nil {
		return nil, err
	}

	cfg.PositionCheckInterval, err = durationOrDefault("POSITION_CHECK_INTERVAL", 30*time.Second)
	if err != nil {
		return nil, err
	}

	cfg.PositionStaleAfter, err = durationOrDefault("POSITION_STALE_AFTER", 60*time.Second)
	if err != nil {
		return nil, err
	}

	cfg.PositionWorkers, err = int32OrDefault("POSITION_WORKERS", 4)
	if err != nil {
		return nil, err
	}
	if cfg.PositionWorkers < 1 {
		return nil, fmt.Errorf("POSITION_WORKERS must be at least 1")
	}

	cfg.PositionQueueSize, err = int32OrDefault("POSITION_QUEUE_SIZE", 100)
	if err != nil {
		return nil, err
	}
	if cfg.PositionQueueSize < 1 {
		return nil, fmt.Errorf("POSITION_QUEUE_SIZE must be at least 1")
	}

	cfg.PushGRPCAddr, err = requiredString("PUSH_GRPC_ADDR")
	if err != nil {
		return nil, err
	}

	cfg.PushRequestTimeout, err = durationOrDefault("PUSH_REQUEST_TIMEOUT", time.Second)
	if err != nil {
		return nil, err
	}

	if err := loadConsumerConfig(cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}

func durationOrDefault(key string, fallback time.Duration) (time.Duration, error) {
	if _, exists := os.LookupEnv(key); !exists {
		return fallback, nil
	}

	return requiredDuration(key)
}

func int32OrDefault(key string, fallback int32) (int32, error) {
	if _, exists := os.LookupEnv(key); !exists {
		return fallback, nil
	}

	return requiredInt32(key)
}

func requiredString(key string) (string, error) {
	value := os.Getenv(key)
	if value == "" {
		return "", fmt.Errorf("%s is required", key)
	}

	return value, nil
}

func requiredDuration(key string) (time.Duration, error) {
	value, err := requiredString(key)
	if err != nil {
		return 0, err
	}

	duration, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("invalid duration for %s: %w", key, err)
	}
	if duration <= 0 {
		return 0, fmt.Errorf("%s must be positive", key)
	}

	return duration, nil
}

func requiredInt32(key string) (int32, error) {
	value, err := requiredString(key)
	if err != nil {
		return 0, err
	}

	number, err := strconv.ParseInt(value, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid integer for %s: %w", key, err)
	}

	return int32(number), nil
}

func requiredBrokers() ([]string, error) {
	value, err := requiredString("BROKER_BROKERS")
	if err != nil {
		return nil, err
	}

	var brokers []string

	for _, broker := range strings.Split(value, ",") {
		broker = strings.TrimSpace(broker)
		if broker == "" {
			return nil, fmt.Errorf("BROKER_BROKERS contains an empty address")
		}

		brokers = append(brokers, broker)
	}

	return brokers, nil
}

func loadConsumerConfig(cfg *Config) error {
	var err error
	cfg.TripCommandsTopic, err = requiredString("TRIP_COMMANDS_TOPIC")
	if err != nil {
		return err
	}
	cfg.TripCommandsDLQTopic, err = requiredString("TRIP_COMMANDS_DLQ_TOPIC")
	if err != nil {
		return err
	}
	cfg.ConsumerReconnectInterval, err = requiredDuration("CONSUMER_RECONNECT_INTERVAL")
	if err != nil {
		return err
	}
	cfg.ConsumerGroup, err = requiredString("CONSUMER_GROUP")
	if err != nil {
		return err
	}
	cfg.ConsumerWorkers, err = requiredInt32("CONSUMER_WORKERS")
	if err != nil {
		return err
	}
	if cfg.ConsumerWorkers < 1 {
		return fmt.Errorf("CONSUMER_WORKERS must be positive")
	}
	cfg.ConsumerBatchSize, err = requiredInt32("CONSUMER_BATCH_SIZE")
	if err != nil {
		return err
	}
	if cfg.ConsumerBatchSize < 1 {
		return fmt.Errorf("CONSUMER_BATCH_SIZE must be positive")
	}
	return nil
}

func loadKafkaConfig(cfg *Config) error {
	var err error
	cfg.BrokerBrokers, err = requiredBrokers()
	if err != nil {
		return err
	}
	cfg.TripEventsTopic, err = requiredString("TRIP_EVENTS_TOPIC")
	if err != nil {
		return err
	}
	cfg.BrokerPublishTimeout, err = requiredDuration("BROKER_PUBLISH_TIMEOUT")
	if err != nil {
		return err
	}
	return nil
}
