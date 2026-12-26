package kafka

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"

	"github.com/verdex4/go-course-avito/internal/model"
)

const producerTracerName = "trip-service/kafka/producer"

type TripCompletedEvent struct {
	EventID    uuid.UUID `json:"event_id"`
	EventType  string    `json:"event_type"`
	TripID     uuid.UUID `json:"trip_id"`
	UserID     uuid.UUID `json:"user_id"`
	DriverID   uuid.UUID `json:"driver_id"`
	Price      int64     `json:"price"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	OccurredAt time.Time `json:"occurred_at"`
}

type Producer struct {
	client          *kgo.Client
	topic           string
	logger          *slog.Logger
	published       metric.Int64Counter
	publishDuration metric.Float64Histogram
}

func NewProducer(brokers []string, topic string, logger *slog.Logger, meter metric.Meter) (*Producer, error) {
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
	)
	if err != nil {
		return nil, fmt.Errorf("create kafka client: %w", err)
	}

	published, _ := meter.Int64Counter(
		"tripgo.events.published",
		metric.WithDescription("Number of published trip events"),
	)

	publishDuration, _ := meter.Float64Histogram(
		"messaging.publish.duration",
		metric.WithDescription("Duration of message publishing to Kafka topic"),
		metric.WithUnit("s"),
	)

	return &Producer{
		client:          client,
		topic:           topic,
		logger:          logger,
		published:       published,
		publishDuration: publishDuration,
	}, nil
}

func (p *Producer) PublishTripCompleted(ctx context.Context, trip *model.Trip) error {
	if trip.FinishedAt == nil {
		return fmt.Errorf("trip %s is not finished", trip.ID)
	}

	tracer := otel.Tracer(producerTracerName)
	ctx, span := tracer.Start(ctx, "kafka.publish",
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(
			semconv.MessagingDestinationName(p.topic),
			attribute.String("messaging.system", "kafka"),
			attribute.String("trip.id", trip.ID.String()),
		),
	)
	defer span.End()

	eventID := uuid.New()
	event := TripCompletedEvent{
		EventID:    eventID,
		EventType:  "trip.completed",
		TripID:     trip.ID,
		UserID:     trip.UserID,
		DriverID:   trip.DriverID,
		Price:      trip.Price,
		StartedAt:  trip.StartedAt,
		FinishedAt: *trip.FinishedAt,
		OccurredAt: time.Now().UTC(),
	}

	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal event: %w", err)
	}

	headers := []kgo.RecordHeader{
		{Key: "event_type", Value: []byte("trip.completed")},
		{Key: "event_id", Value: []byte(eventID.String())},
		{Key: "content-type", Value: []byte("application/json")},
	}

	carrier := NewHeadersCarrier(&headers)
	otel.GetTextMapPropagator().Inject(ctx, carrier)

	record := &kgo.Record{
		Topic:   p.topic,
		Key:     []byte(trip.ID.String()),
		Value:   payload,
		Headers: headers,
	}

	startTime := time.Now()
	err = p.client.ProduceSync(ctx, record).FirstErr()
	duration := time.Since(startTime).Seconds()

	p.publishDuration.Record(ctx, duration,
		metric.WithAttributes(
			attribute.String("messaging.destination.name", p.topic),
		),
	)

	if err != nil {
		span.RecordError(err)
		p.logger.ErrorContext(ctx, "failed to publish trip completed event",
			"trip_id", trip.ID.String(),
			"event_id", eventID.String(),
			"error", err,
		)
		p.published.Add(ctx, 1,
			metric.WithAttributes(
				attribute.String("event_type", "trip.completed"),
				attribute.String("result", "error"),
			),
		)
		return fmt.Errorf("produce trip completed event: %w", err)
	}

	p.logger.InfoContext(ctx, "published trip completed event",
		"trip_id", trip.ID.String(),
		"event_id", eventID.String(),
	)
	p.published.Add(ctx, 1,
		metric.WithAttributes(
			attribute.String("event_type", "trip.completed"),
			attribute.String("result", "ok"),
		),
	)

	return nil
}

func (p *Producer) Close() {
	p.client.Close()
}
