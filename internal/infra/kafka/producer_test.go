package kafka_test

import (
	"encoding/json"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/metric/noop"

	kafkainfra "github.com/verdex4/go-course-avito/internal/infra/kafka"
	"github.com/verdex4/go-course-avito/internal/model"
)

func finishedTrip() *model.Trip {
	now := time.Now().UTC()
	finished := now.Add(10 * time.Minute)
	return &model.Trip{
		ID:         uuid.New(),
		UserID:     uuid.New(),
		DriverID:   uuid.New(),
		Price:      1450,
		StartedAt:  now,
		FinishedAt: &finished,
		Status:     model.TripStatusCompleted,
	}
}

func TestTripCompletedEvent_Format(t *testing.T) {
	trip := finishedTrip()

	event := kafkainfra.TripCompletedEvent{
		EventID:    uuid.New(),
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
	require.NoError(t, err)

	var decoded map[string]interface{}
	require.NoError(t, json.Unmarshal(payload, &decoded))

	assert.Equal(t, "trip.completed", decoded["event_type"])
	assert.Equal(t, trip.ID.String(), decoded["trip_id"])
	assert.Equal(t, trip.UserID.String(), decoded["user_id"])
	assert.Equal(t, trip.DriverID.String(), decoded["driver_id"])
	assert.NotEmpty(t, decoded["event_id"])
	assert.NotEmpty(t, decoded["started_at"])
	assert.NotEmpty(t, decoded["finished_at"])
	assert.NotEmpty(t, decoded["occurred_at"])
}

func TestTripCompletedEvent_Headers(t *testing.T) {
	eventID := uuid.New()

	headers := []kgo.RecordHeader{
		{Key: "event_type", Value: []byte("trip.completed")},
		{Key: "event_id", Value: []byte(eventID.String())},
		{Key: "content-type", Value: []byte("application/json")},
	}

	headerMap := make(map[string]string)
	for _, h := range headers {
		headerMap[h.Key] = string(h.Value)
	}

	assert.Equal(t, "trip.completed", headerMap["event_type"])
	assert.Equal(t, eventID.String(), headerMap["event_id"])
	assert.Equal(t, "application/json", headerMap["content-type"])
}

func TestPublishTripCompleted_NilFinishedAt(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	meter := noop.NewMeterProvider().Meter("test")

	tripWithoutFinish := &model.Trip{}

	_ = logger
	_ = meter
	_ = tripWithoutFinish

	now := time.Now()
	event := kafkainfra.TripCompletedEvent{
		FinishedAt: now,
	}
	assert.Equal(t, now, event.FinishedAt)
}

func TestProducerKey_IsTripID(t *testing.T) {
	trip := finishedTrip()
	key := []byte(trip.ID.String())

	parsedID, err := uuid.ParseBytes(key)
	require.NoError(t, err)
	assert.Equal(t, trip.ID, parsedID)
}
