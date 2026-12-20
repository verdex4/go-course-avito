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
	lag         metric.Int64Gauge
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
	opts ...kgo.Opt,
) (*Consumer, error) {
	defaultOpts := make([]kgo.Opt, 0, 4+len(opts))
	defaultOpts = append(defaultOpts,
		kgo.SeedBrokers(brokers...),
		kgo.ConsumerGroup(consumerGroup),
		kgo.ConsumeTopics(topic),
		kgo.DisableAutoCommit(),
	)
	defaultOpts = append(defaultOpts, opts...)

	client, err := kgo.NewClient(defaultOpts...)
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

	lag, _ := meter.Int64Gauge(
		"tripgo.consumer.lag",
		metric.WithDescription("Number of unread messages in the topic"),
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
		lag:         lag,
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

		c.updateLag(ctx, fetches)

		fetches.EachRecord(func(record *kgo.Record) {
			c.processRecord(ctx, record)
		})
	}
}

func (c *Consumer) updateLag(ctx context.Context, fetches kgo.Fetches) {
	var totalLag int64
	fetches.EachPartition(func(p kgo.FetchTopicPartition) {
		if p.HighWatermark > 0 {
			lastOffset := int64(-1)
			p.EachRecord(func(r *kgo.Record) {
				if r.Offset > lastOffset {
					lastOffset = r.Offset
				}
			})

			if lastOffset >= 0 {
				lag := p.HighWatermark - lastOffset - 1
				if lag > 0 {
					totalLag += lag
				}
			}
		}
	})
	c.lag.Record(ctx, totalLag)
}

func (c *Consumer) Close() {
	c.client.Close()
	c.dlqClient.Close()
}
