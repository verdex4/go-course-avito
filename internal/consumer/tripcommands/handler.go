package tripcommands

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	kafka "github.com/verdex4/go-course-avito/internal/infra/kafka"
	"github.com/verdex4/go-course-avito/internal/model"
	createUC "github.com/verdex4/go-course-avito/internal/usecase/trip/create"
)

const consumerTracerName = "trip-service/kafka/consumer"

func (c *Consumer) processRecord(ctx context.Context, record *kgo.Record) {
	handleErr := c.handle(ctx, record)

	if handleErr != nil {
		c.logger.ErrorContext(ctx, "failed to process command, sending to DLQ",
			"topic", record.Topic,
			"partition", record.Partition,
			"offset", record.Offset,
			"error", handleErr,
		)
		c.sendToDLQ(ctx, record, handleErr)
		c.consumed.Add(ctx, 1, metric.WithAttributes(attribute.String("result", "dlq")))
	}

	if err := c.client.CommitRecords(ctx, record); err != nil {
		c.logger.ErrorContext(ctx, "failed to commit offset",
			"topic", record.Topic,
			"partition", record.Partition,
			"offset", record.Offset,
			"error", err,
		)
	}
}

func (c *Consumer) handle(ctx context.Context, record *kgo.Record) error {
	carrier := kafka.NewHeadersCarrier(&record.Headers)
	ctx = otel.GetTextMapPropagator().Extract(ctx, carrier)

	tracer := otel.Tracer(consumerTracerName)
	ctx, span := tracer.Start(ctx, "kafka.consume",
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(
			attribute.String("messaging.system", "kafka"),
			attribute.String("messaging.destination.name", record.Topic),
		),
	)
	defer span.End()

	var cmd CreateTripCommand
	if err := unmarshalCommand(record.Value, &cmd); err != nil {
		span.RecordError(err)
		return err
	}

	tripID := uuid.New()
	var isDuplicate bool
	var createdTrip *model.Trip

	err := c.tx.Do(ctx, func(txCtx context.Context) error {
		inserted, err := c.commandRepo.SaveProcessedCommand(txCtx, cmd.CommandID, tripID)
		if err != nil {
			return fmt.Errorf("save processed command: %w", err)
		}

		if !inserted {
			isDuplicate = true
			return nil
		}

		in := createUC.Input{
			ID:       &tripID,
			UserID:   cmd.UserID,
			DriverID: cmd.DriverID,
			StartPoint: model.Coordinates{
				Latitude:  cmd.StartPoint.Latitude,
				Longitude: cmd.StartPoint.Longitude,
			},
			EndPoint: model.Coordinates{
				Latitude:  cmd.EndPoint.Latitude,
				Longitude: cmd.EndPoint.Longitude,
			},
			Price: cmd.Price,
		}

		trip, _, createErr := c.uc.Execute(txCtx, in)
		if createErr != nil {
			return fmt.Errorf("create trip: %w", createErr)
		}

		createdTrip = trip
		return nil
	})
	if err != nil {
		span.RecordError(err)
		return err
	}

	if isDuplicate {
		c.logger.InfoContext(ctx, "duplicate command, skipping",
			"command_id", cmd.CommandID,
		)
		c.consumed.Add(ctx, 1, metric.WithAttributes(attribute.String("result", "duplicate")))
		return nil
	}

	c.logger.InfoContext(ctx, "trip created from command",
		"command_id", cmd.CommandID,
		"trip_id", createdTrip.ID,
	)
	c.consumed.Add(ctx, 1, metric.WithAttributes(attribute.String("result", "ok")))
	return nil
}

func (c *Consumer) sendToDLQ(ctx context.Context, record *kgo.Record, reason error) {
	headers := slices.Clone(record.Headers)
	headers = append(headers,
		kgo.RecordHeader{Key: "dlq.reason", Value: []byte("processing_failed")},
		kgo.RecordHeader{Key: "dlq.error", Value: []byte(reason.Error())},
		kgo.RecordHeader{Key: "dlq.original_topic", Value: []byte(record.Topic)},
		kgo.RecordHeader{Key: "dlq.original_partition", Value: []byte(strconv.Itoa(int(record.Partition)))},
		kgo.RecordHeader{Key: "dlq.original_offset", Value: []byte(strconv.FormatInt(record.Offset, 10))},
		kgo.RecordHeader{Key: "dlq.occurred_at", Value: []byte(time.Now().UTC().Format(time.RFC3339))},
	)

	dlqRecord := &kgo.Record{
		Topic:   c.dlqTopic,
		Key:     record.Key,
		Value:   record.Value,
		Headers: headers,
	}

	if err := c.dlqClient.ProduceSync(ctx, dlqRecord).FirstErr(); err != nil {
		c.logger.ErrorContext(ctx, "failed to send message to DLQ",
			"topic", record.Topic,
			"partition", record.Partition,
			"offset", record.Offset,
			"error", err,
		)
	}
}

func validateCommand(cmd *CreateTripCommand) error {
	var errs []string

	if cmd.CommandID == uuid.Nil {
		errs = append(errs, "command_id is required")
	}
	if cmd.UserID == uuid.Nil {
		errs = append(errs, "user_id is required")
	}
	if cmd.DriverID == uuid.Nil {
		errs = append(errs, "driver_id is required")
	}
	if cmd.Price < 0 {
		errs = append(errs, "price must be non-negative")
	}
	if cmd.StartPoint.Latitude < -90 || cmd.StartPoint.Latitude > 90 {
		errs = append(errs, "start_point.latitude must be between -90 and 90")
	}
	if cmd.StartPoint.Longitude < -180 || cmd.StartPoint.Longitude > 180 {
		errs = append(errs, "start_point.longitude must be between -180 and 180")
	}
	if cmd.EndPoint.Latitude < -90 || cmd.EndPoint.Latitude > 90 {
		errs = append(errs, "end_point.latitude must be between -90 and 90")
	}
	if cmd.EndPoint.Longitude < -180 || cmd.EndPoint.Longitude > 180 {
		errs = append(errs, "end_point.longitude must be between -180 and 180")
	}

	if len(errs) > 0 {
		return fmt.Errorf("validation errors: %s", strings.Join(errs, "; "))
	}

	return nil
}
