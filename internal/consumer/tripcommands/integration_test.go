//go:build integration

package tripcommands_test

import (
	"context"
	"encoding/json"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"

	"github.com/verdex4/go-course-avito/internal/consumer/tripcommands"
	"github.com/verdex4/go-course-avito/internal/infra/postgres/transaction"
	"github.com/verdex4/go-course-avito/internal/model"
	repoTrip "github.com/verdex4/go-course-avito/internal/repository/trip"
	createUC "github.com/verdex4/go-course-avito/internal/usecase/trip/create"
)

func TestMain(m *testing.M) {
	if _, file, _, ok := runtime.Caller(0); ok {
		root := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(file))))
		envPath := filepath.Join(root, ".env")

		if err := godotenv.Load(envPath); err != nil {
			log.Printf("WARN: failed to download %s: %v", envPath, err)
		} else {
			log.Printf("INFO: downloaded %s", envPath)
		}
	}

	code := m.Run()
	os.Exit(code)
}

type metricsImpl struct {
	counter metric.Int64Counter
}

func (m *metricsImpl) AddTripCreated(ctx context.Context, n int64) {
	m.counter.Add(ctx, n)
}

func testEnv(t *testing.T) (dbURL string, brokers []string, topic, dlqTopic, consumerGroup string) {
	t.Helper()

	dbURL = mustGetEnv(t, "DATABASE_URL")
	brokers = strings.Split(mustGetEnv(t, "BROKER_BROKERS"), ",")
	topic = mustGetEnv(t, "TRIP_COMMANDS_TOPIC")
	dlqTopic = mustGetEnv(t, "TRIP_COMMANDS_DLQ_TOPIC")
	consumerGroup = getEnvOrDefault("CONSUMER_GROUP", "trip-service") + "-test-" + uuid.NewString()[:8]

	return dbURL, brokers, topic, dlqTopic, consumerGroup
}

func mustGetEnv(t *testing.T, key string) string {
	t.Helper()
	value := os.Getenv(key)
	if value == "" {
		t.Fatalf("%s must be set (run: tripgoctl environment start)", key)
	}
	return value
}

func getEnvOrDefault(key, defaultValue string) string {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	return value
}

func setupDB(t *testing.T, dbURL string) (*pgxpool.Pool, func()) {
	t.Helper()

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	require.NoError(t, err, "failed to connect to database")

	_, err = pool.Exec(ctx, "TRUNCATE TABLE trip_positions, trip_status_history, processed_commands, trips CASCADE")
	require.NoError(t, err, "failed to truncate tables")

	cleanup := func() {
		pool.Close()
	}

	return pool, cleanup
}

func createTopicIfNotExists(t *testing.T, brokers []string, topic string) {
	t.Helper()

	partitions := int32(1)

	ctx := context.Background()
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	require.NoError(t, err, "failed to create kafka admin client")
	defer client.Close()

	admin := kadm.NewClient(client)

	topicsMetadata, err := admin.ListTopics(ctx)
	require.NoError(t, err, "failed to list topics")

	if _, exists := topicsMetadata[topic]; exists {
		t.Logf("Topic %s already exists", topic)
		return
	}

	resp, err := admin.CreateTopics(ctx, partitions, 1, nil, topic)
	require.NoError(t, err, "failed to create topic")

	for _, r := range resp {
		require.NoError(t, r.Err, "topic creation failed: %v", r.Err)
	}

	t.Logf("Created topic %s with %d partitions", topic, partitions)
}

func produceCommand(t *testing.T, brokers []string, topic string, cmd tripcommands.CreateTripCommand) {
	t.Helper()

	ctx := context.Background()
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	require.NoError(t, err, "failed to create kafka producer")
	defer client.Close()

	payload, err := json.Marshal(cmd)
	require.NoError(t, err, "failed to marshal command")

	record := &kgo.Record{
		Topic: topic,
		Key:   []byte(cmd.CommandID.String()),
		Value: payload,
		Headers: []kgo.RecordHeader{
			{Key: "content-type", Value: []byte("application/json")},
		},
	}

	err = client.ProduceSync(ctx, record).FirstErr()
	require.NoError(t, err, "failed to produce command")

	t.Logf("Produced command %s to topic %s", cmd.CommandID, topic)
}

func TestCreateTripCommand_Integration(t *testing.T) {
	dbURL, brokers, topic, dlqTopic, consumerGroup := testEnv(t)
	pool, cleanup := setupDB(t, dbURL)
	defer cleanup()

	createTopicIfNotExists(t, brokers, topic)
	createTopicIfNotExists(t, brokers, dlqTopic)

	tripRepo := repoTrip.New(pool)
	txManager := transaction.New(pool)
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
	meter := noop.NewMeterProvider().Meter("test")

	tripsCreated, _ := meter.Int64Counter("tripgo.trips.created")
	metricsAdapter := &metricsImpl{counter: tripsCreated}

	createTripUC := createUC.New(tripRepo, txManager, metricsAdapter)

	consumer, err := tripcommands.New(
		brokers,
		topic,
		dlqTopic,
		consumerGroup,
		createTripUC,
		tripRepo,
		txManager,
		logger,
		meter,
		kgo.ConsumeResetOffset(kgo.NewOffset().AtEnd()),
	)
	require.NoError(t, err, "failed to create consumer")
	defer consumer.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	consumerDone := make(chan struct{})
	go func() {
		defer close(consumerDone)
		consumer.Start(ctx)
	}()

	cmd := tripcommands.CreateTripCommand{
		CommandID:  uuid.New(),
		UserID:     uuid.New(),
		DriverID:   uuid.New(),
		StartPoint: model.Coordinates{Latitude: 59.9343, Longitude: 30.3351},
		EndPoint:   model.Coordinates{Latitude: 59.9311, Longitude: 30.3609},
		Price:      2500,
		IssuedAt:   time.Now().UTC(),
	}

	produceCommand(t, brokers, topic, cmd)

	var trip *model.Trip
	require.Eventually(t, func() bool {
		var err error
		trip, err = getTripByCommandID(t, pool, cmd.CommandID)
		return err == nil && trip != nil
	}, 15*time.Second, 200*time.Millisecond, "trip should appear in database")

	assert.Equal(t, cmd.UserID, trip.UserID, "user_id should match")
	assert.Equal(t, cmd.DriverID, trip.DriverID, "driver_id should match")
	assert.Equal(t, cmd.Price, trip.Price, "price should match")
	assert.Equal(t, model.TripStatusActive, trip.Status, "status should be active")
	assert.InDelta(t, cmd.StartPoint.Latitude, trip.StartPoint.Latitude, 0.0001, "start latitude should match")
	assert.InDelta(t, cmd.StartPoint.Longitude, trip.StartPoint.Longitude, 0.0001, "start longitude should match")
	assert.InDelta(t, cmd.EndPoint.Latitude, trip.EndPoint.Latitude, 0.0001, "end latitude should match")
	assert.InDelta(t, cmd.EndPoint.Longitude, trip.EndPoint.Longitude, 0.0001, "end longitude should match")

	t.Logf("Trip created successfully: ID=%s, UserID=%s", trip.ID, trip.UserID)

	cancel()

	select {
	case <-consumerDone:
		t.Log("Consumer stopped gracefully")
	case <-time.After(5 * time.Second):
		t.Error("Consumer did not stop within timeout")
	}
}

func TestCreateTripCommand_Idempotency(t *testing.T) {
	dbURL, brokers, topic, dlqTopic, consumerGroup := testEnv(t)
	pool, cleanup := setupDB(t, dbURL)
	defer cleanup()

	createTopicIfNotExists(t, brokers, topic)
	createTopicIfNotExists(t, brokers, dlqTopic)

	tripRepo := repoTrip.New(pool)
	txManager := transaction.New(pool)
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
	meter := noop.NewMeterProvider().Meter("test")

	tripsCreated, _ := meter.Int64Counter("tripgo.trips.created")
	metricsAdapter := &metricsImpl{counter: tripsCreated}

	createTripUC := createUC.New(tripRepo, txManager, metricsAdapter)

	consumer, err := tripcommands.New(
		brokers,
		topic,
		dlqTopic,
		consumerGroup+"-idempotency",
		createTripUC,
		tripRepo,
		txManager,
		logger,
		meter,
		kgo.ConsumeResetOffset(kgo.NewOffset().AtEnd()),
	)
	require.NoError(t, err)
	defer consumer.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	consumerDone := make(chan struct{})
	go func() {
		defer close(consumerDone)
		consumer.Start(ctx)
	}()

	cmd := tripcommands.CreateTripCommand{
		CommandID:  uuid.New(),
		UserID:     uuid.New(),
		DriverID:   uuid.New(),
		StartPoint: model.Coordinates{Latitude: 59.9343, Longitude: 30.3351},
		EndPoint:   model.Coordinates{Latitude: 59.9311, Longitude: 30.3609},
		Price:      3000,
		IssuedAt:   time.Now().UTC(),
	}

	produceCommand(t, brokers, topic, cmd)

	var firstTrip *model.Trip
	require.Eventually(t, func() bool {
		var err error
		firstTrip, err = getTripByCommandID(t, pool, cmd.CommandID)
		return err == nil && firstTrip != nil
	}, 10*time.Second, 200*time.Millisecond)

	firstTripID := firstTrip.ID
	t.Logf("First trip created: ID=%s", firstTripID)

	produceCommand(t, brokers, topic, cmd)

	time.Sleep(2 * time.Second)

	tripCount := countTripsByCommandID(t, pool, cmd.CommandID)
	assert.Equal(t, 1, tripCount, "only one trip should exist for the command")

	trip, err := getTripByCommandID(t, pool, cmd.CommandID)
	require.NoError(t, err)
	assert.Equal(t, firstTripID, trip.ID, "trip ID should not change on duplicate command")

	t.Log("Idempotency check passed: duplicate command did not create a new trip")

	cancel()
	<-consumerDone
}

func getTripByCommandID(t *testing.T, pool *pgxpool.Pool, commandID uuid.UUID) (*model.Trip, error) {
	t.Helper()

	query := `
		SELECT t.id, t.user_id, t.driver_id, 
		       t.start_latitude, t.start_longitude,
		       t.end_latitude, t.end_longitude,
		       t.price, t.status, t.started_at, t.finished_at, t.last_position_at, t.created_at, t.updated_at
		FROM trips t
		INNER JOIN processed_commands pc ON pc.trip_id = t.id
		WHERE pc.command_id = $1
	`

	var trip model.Trip
	var finishedAt, lastPositionAt *time.Time

	err := pool.QueryRow(context.Background(), query, commandID).Scan(
		&trip.ID,
		&trip.UserID,
		&trip.DriverID,
		&trip.StartPoint.Latitude,
		&trip.StartPoint.Longitude,
		&trip.EndPoint.Latitude,
		&trip.EndPoint.Longitude,
		&trip.Price,
		&trip.Status,
		&trip.StartedAt,
		&finishedAt,
		&lastPositionAt,
		&trip.CreatedAt,
		&trip.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	trip.FinishedAt = finishedAt
	trip.LastPositionAt = lastPositionAt

	return &trip, nil
}

func countTripsByCommandID(t *testing.T, pool *pgxpool.Pool, commandID uuid.UUID) int {
	t.Helper()

	var count int
	err := pool.QueryRow(
		context.Background(),
		"SELECT COUNT(*) FROM processed_commands WHERE command_id = $1",
		commandID,
	).Scan(&count)
	require.NoError(t, err)

	return count
}
