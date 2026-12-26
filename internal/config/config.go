package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	HTTPAddr        string
	DatabaseURL     string
	LogLevel        string
	ShutdownTimeout time.Duration

	HTTPReadTimeout       time.Duration
	HTTPReadHeaderTimeout time.Duration
	HTTPWriteTimeout      time.Duration
	HTTPIdleTimeout       time.Duration

	DatabaseMaxConns        int32
	DatabaseMinConns        int32
	DatabaseMaxConnLifetime time.Duration
	DatabaseConnectTimeout  time.Duration
	DatabaseQueryTimeout    time.Duration

	OtelEndpoint      string
	OtelProtocol      string
	OtelTracesSampler string

	PositionCheckInterval time.Duration
	PositionStaleAfter    time.Duration
	PositionWorkers       int
	PositionQueueSize     int
	PushRequestTimeout    time.Duration

	GRPCAddr             string
	PushGRPCAddr         string
	BrokerBrokers        string
	TripEventsTopic      string
	TripCommandsTopic    string
	TripCommandsDLQTopic string
	ConsumerGroup        string
}

func Load() (*Config, error) {
	cfg := &Config{
		HTTPReadTimeout:       10 * time.Second,
		HTTPReadHeaderTimeout: 5 * time.Second,
		HTTPWriteTimeout:      30 * time.Second,
		HTTPIdleTimeout:       60 * time.Second,
	}

	httpAddr := os.Getenv("HTTP_ADDR")
	if httpAddr == "" {
		return nil, fmt.Errorf("HTTP_ADDR is required")
	}
	cfg.HTTPAddr = httpAddr

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	cfg.DatabaseURL = databaseURL

	logLevel := os.Getenv("LOG_LEVEL")
	if logLevel == "" {
		return nil, fmt.Errorf("LOG_LEVEL is required")
	}
	cfg.LogLevel = logLevel

	shutdownTimeout, err := parseDuration("SHUTDOWN_TIMEOUT", "30s")
	if err != nil {
		return nil, fmt.Errorf("invalid SHUTDOWN_TIMEOUT: %w", err)
	}
	cfg.ShutdownTimeout = shutdownTimeout

	maxConns, err := parseInt32("DATABASE_MAX_CONNS", 10)
	if err != nil {
		return nil, fmt.Errorf("invalid DATABASE_MAX_CONNS: %w", err)
	}
	cfg.DatabaseMaxConns = maxConns

	minConns, err := parseInt32("DATABASE_MIN_CONNS", 2)
	if err != nil {
		return nil, fmt.Errorf("invalid DATABASE_MIN_CONNS: %w", err)
	}
	cfg.DatabaseMinConns = minConns

	connectTimeout, err := parseDuration("DATABASE_CONNECT_TIMEOUT", "5s")
	if err != nil {
		return nil, fmt.Errorf("invalid DATABASE_CONNECT_TIMEOUT: %w", err)
	}
	cfg.DatabaseConnectTimeout = connectTimeout

	queryTimeout, err := parseDuration("DATABASE_QUERY_TIMEOUT", "30s")
	if err != nil {
		return nil, fmt.Errorf("invalid DATABASE_QUERY_TIMEOUT: %w", err)
	}
	cfg.DatabaseQueryTimeout = queryTimeout

	maxConnLifetime, err := parseDuration("DATABASE_MAX_CONN_LIFETIME", "1h")
	if err != nil {
		return nil, fmt.Errorf("invalid DATABASE_MAX_CONN_LIFETIME: %w", err)
	}
	cfg.DatabaseMaxConnLifetime = maxConnLifetime

	otelEndpoint := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	if otelEndpoint == "" {
		return nil, fmt.Errorf("OTEL_EXPORTER_OTLP_ENDPOINT is required")
	}
	cfg.OtelEndpoint = otelEndpoint

	otelProtocol := os.Getenv("OTEL_EXPORTER_OTLP_PROTOCOL")
	if otelProtocol == "" {
		return nil, fmt.Errorf("OTEL_EXPORTER_OTLP_PROTOCOL is required")
	}
	cfg.OtelProtocol = otelProtocol

	otelTracesSampler := os.Getenv("OTEL_TRACES_SAMPLER")
	if otelTracesSampler == "" {
		return nil, fmt.Errorf("OTEL_TRACES_SAMPLER is required")
	}
	cfg.OtelTracesSampler = otelTracesSampler

	positionCheckInterval, err := parseDuration("POSITION_CHECK_INTERVAL", "30s")
	if err != nil {
		return nil, fmt.Errorf("invalid POSITION_CHECK_INTERVAL: %w", err)
	}
	cfg.PositionCheckInterval = positionCheckInterval

	positionStaleAfter, err := parseDuration("POSITION_STALE_AFTER", "60s")
	if err != nil {
		return nil, fmt.Errorf("invalid POSITION_STALE_AFTER: %w", err)
	}
	cfg.PositionStaleAfter = positionStaleAfter

	positionWorkers, err := parseInt("POSITION_WORKERS", 4)
	if err != nil {
		return nil, fmt.Errorf("invalid POSITION_WORKERS: %w", err)
	}
	cfg.PositionWorkers = positionWorkers

	positionQueueSize, err := parseInt("POSITION_QUEUE_SIZE", 100)
	if err != nil {
		return nil, fmt.Errorf("invalid POSITION_QUEUE_SIZE: %w", err)
	}
	cfg.PositionQueueSize = positionQueueSize

	pushRequestTimeout, err := parseDuration("PUSH_REQUEST_TIMEOUT", "1s")
	if err != nil {
		return nil, fmt.Errorf("invalid PUSH_REQUEST_TIMEOUT: %w", err)
	}
	cfg.PushRequestTimeout = pushRequestTimeout

	grpcAddr := os.Getenv("GRPC_ADDR")
	if grpcAddr == "" {
		return nil, fmt.Errorf("GRPC_ADDR is required")
	}
	cfg.GRPCAddr = grpcAddr

	pushGRPCAddr := os.Getenv("PUSH_GRPC_ADDR")
	if pushGRPCAddr == "" {
		return nil, fmt.Errorf("PUSH_GRPC_ADDR is required")
	}
	cfg.PushGRPCAddr = pushGRPCAddr

	brokerBrokers := os.Getenv("BROKER_BROKERS")
	if brokerBrokers == "" {
		return nil, fmt.Errorf("BROKER_BROKERS is required")
	}
	cfg.BrokerBrokers = brokerBrokers

	tripEventsTopic := os.Getenv("TRIP_EVENTS_TOPIC")
	if tripEventsTopic == "" {
		return nil, fmt.Errorf("TRIP_EVENTS_TOPIC is required")
	}
	cfg.TripEventsTopic = tripEventsTopic

	tripCommandsTopic := os.Getenv("TRIP_COMMANDS_TOPIC")
	if tripCommandsTopic == "" {
		return nil, fmt.Errorf("TRIP_COMMANDS_TOPIC is required")
	}
	cfg.TripCommandsTopic = tripCommandsTopic

	tripCommandsDLQTopic := os.Getenv("TRIP_COMMANDS_DLQ_TOPIC")
	if tripCommandsDLQTopic == "" {
		return nil, fmt.Errorf("TRIP_COMMANDS_DLQ_TOPIC is required")
	}
	cfg.TripCommandsDLQTopic = tripCommandsDLQTopic

	consumerGroup := os.Getenv("CONSUMER_GROUP")
	if consumerGroup == "" {
		return nil, fmt.Errorf("CONSUMER_GROUP is required")
	}
	cfg.ConsumerGroup = consumerGroup

	return cfg, nil
}

func parseDuration(key, defaultValue string) (time.Duration, error) {
	value := os.Getenv(key)
	if value == "" {
		value = defaultValue
	}
	return time.ParseDuration(value)
}

func parseInt32(key string, defaultValue int32) (int32, error) {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue, nil
	}
	res64, err := strconv.ParseInt(value, 10, 32)
	if err != nil {
		return defaultValue, err
	}

	return int32(res64), nil
}

func parseInt(key string, defaultValue int) (int, error) {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue, nil
	}
	res, err := strconv.Atoi(value)
	if err != nil {
		return defaultValue, err
	}
	return res, nil
}
