package tripcommands

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/metric"

	"github.com/verdex4/go-course-avito/internal/model"
	createUC "github.com/verdex4/go-course-avito/internal/usecase/trip/create"
)

type CreateTripCommand struct {
	CommandID  uuid.UUID         `json:"command_id"`
	UserID     uuid.UUID         `json:"user_id"`
	DriverID   uuid.UUID         `json:"driver_id"`
	StartPoint model.Coordinates `json:"start_point"`
	EndPoint   model.Coordinates `json:"end_point"`
	Price      int64             `json:"price"`
	IssuedAt   time.Time         `json:"issued_at"`
}

//go:generate mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}_test

type tripUseCase interface {
	Execute(ctx context.Context, in createUC.Input) (*model.Trip, bool, error)
}

type commandRepository interface {
	SaveProcessedCommand(ctx context.Context, commandID, tripID uuid.UUID) (bool, error)
}

type txManager interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
}

type Consumer struct {
	client      *kgo.Client
	dlqClient   *kgo.Client
	dlqTopic    string
	uc          tripUseCase
	commandRepo commandRepository
	tx          txManager
	logger      *slog.Logger
	consumed    metric.Int64Counter
}

func New(
	brokers []string,
	topic string,
	dlqTopic string,
	consumerGroup string,
	uc tripUseCase,
	commandRepo commandRepository,
	tx txManager,
	logger *slog.Logger,
	meter metric.Meter,
) (*Consumer, error) {
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ConsumerGroup(consumerGroup),
		kgo.ConsumeTopics(topic),
		kgo.DisableAutoCommit(),
	)
	if err != nil {
		return nil, fmt.Errorf("create kafka consumer client: %w", err)
	}

	dlqClient, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
	)
	if err != nil {
		client.Close()
		return nil, fmt.Errorf("create kafka dlq producer client: %w", err)
	}

	consumed, _ := meter.Int64Counter(
		"tripgo.commands.consumed",
		metric.WithDescription("Number of consumed trip commands"),
	)

	return &Consumer{
		client:      client,
		dlqClient:   dlqClient,
		dlqTopic:    dlqTopic,
		uc:          uc,
		commandRepo: commandRepo,
		tx:          tx,
		logger:      logger,
		consumed:    consumed,
	}, nil
}

func (c *Consumer) Start(ctx context.Context) {
	for {
		fetches := c.client.PollFetches(ctx)
		if fetches.IsClientClosed() {
			return
		}
		if err := ctx.Err(); err != nil {
			return
		}

		fetches.EachError(func(_ string, _ int32, err error) {
			c.logger.ErrorContext(ctx, "kafka fetch error", "error", err)
		})

		fetches.EachRecord(func(record *kgo.Record) {
			c.processRecord(ctx, record)
		})
	}
}

func (c *Consumer) Close() {
	c.client.Close()
	c.dlqClient.Close()
}
