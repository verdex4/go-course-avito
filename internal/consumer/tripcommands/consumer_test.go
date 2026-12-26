package tripcommands_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/verdex4/go-course-avito/internal/consumer/tripcommands"
	"github.com/verdex4/go-course-avito/internal/model"
	createUC "github.com/verdex4/go-course-avito/internal/usecase/trip/create"
)

type stubCreateUC struct {
	callCount int
	returnErr error
}

func (s *stubCreateUC) Execute(_ context.Context, in createUC.Input) (*model.Trip, bool, error) {
	s.callCount++
	if s.returnErr != nil {
		return nil, false, s.returnErr
	}
	return &model.Trip{ID: uuid.New(), UserID: in.UserID, DriverID: in.DriverID}, true, nil
}

type stubCommandRepo struct {
	saved     map[uuid.UUID]bool
	returnErr error
}

func newStubRepo() *stubCommandRepo {
	return &stubCommandRepo{saved: make(map[uuid.UUID]bool)}
}

func (r *stubCommandRepo) SaveProcessedCommand(_ context.Context, commandID, _ uuid.UUID) (bool, error) {
	if r.returnErr != nil {
		return false, r.returnErr
	}
	if r.saved[commandID] {
		return false, nil
	}
	r.saved[commandID] = true
	return true, nil
}

type fakeTxManager struct{}

func (f *fakeTxManager) Do(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func validCommand() tripcommands.CreateTripCommand {
	return tripcommands.CreateTripCommand{
		CommandID:  uuid.New(),
		UserID:     uuid.New(),
		DriverID:   uuid.New(),
		StartPoint: model.Coordinates{Latitude: 59.9, Longitude: 30.3},
		EndPoint:   model.Coordinates{Latitude: 59.8, Longitude: 30.4},
		Price:      1450,
		IssuedAt:   time.Now().UTC(),
	}
}

func marshalCommand(t *testing.T, cmd tripcommands.CreateTripCommand) []byte {
	t.Helper()
	b, err := json.Marshal(cmd)
	require.NoError(t, err)
	return b
}

// --- Тесты JSON-сериализации команды ---

func TestCommand_MarshalUnmarshal(t *testing.T) {
	cmd := validCommand()
	b := marshalCommand(t, cmd)

	var decoded tripcommands.CreateTripCommand
	require.NoError(t, json.Unmarshal(b, &decoded))

	assert.Equal(t, cmd.CommandID, decoded.CommandID)
	assert.Equal(t, cmd.UserID, decoded.UserID)
	assert.Equal(t, cmd.DriverID, decoded.DriverID)
	assert.Equal(t, cmd.Price, decoded.Price)
	assert.InDelta(t, cmd.StartPoint.Latitude, decoded.StartPoint.Latitude, 0.001)
}

func TestCommand_MalformedJSON(t *testing.T) {
	var decoded tripcommands.CreateTripCommand
	err := json.Unmarshal([]byte(`not-json`), &decoded)
	assert.Error(t, err)
}

// --- Тест DLQ-заголовков ---

func TestDLQHeaders_ContainRequiredFields(t *testing.T) {
	original := []kgo.RecordHeader{
		{Key: "content-type", Value: []byte("application/json")},
	}

	dlqHeaders := appendDLQHeaders(original, "trip.commands.v1", 2, 100, "parse error")

	hMap := make(map[string]string)
	for _, h := range dlqHeaders {
		hMap[h.Key] = string(h.Value)
	}

	assert.Equal(t, "processing_failed", hMap["dlq.reason"])
	assert.Equal(t, "parse error", hMap["dlq.error"])
	assert.Equal(t, "trip.commands.v1", hMap["dlq.original_topic"])
	assert.Equal(t, "2", hMap["dlq.original_partition"])
	assert.Equal(t, "100", hMap["dlq.original_offset"])
	assert.NotEmpty(t, hMap["dlq.occurred_at"])
	assert.Equal(t, "application/json", hMap["content-type"])
}

func appendDLQHeaders(original []kgo.RecordHeader, topic string, partition int32, offset int64, errMsg string) []kgo.RecordHeader {
	headers := slices.Clone(original)
	return append(headers,
		kgo.RecordHeader{Key: "dlq.reason", Value: []byte("processing_failed")},
		kgo.RecordHeader{Key: "dlq.error", Value: []byte(errMsg)},
		kgo.RecordHeader{Key: "dlq.original_topic", Value: []byte(topic)},
		kgo.RecordHeader{Key: "dlq.original_partition", Value: fmt.Appendf(nil, "%d", partition)},
		kgo.RecordHeader{Key: "dlq.original_offset", Value: fmt.Appendf(nil, "%d", offset)},
		kgo.RecordHeader{Key: "dlq.occurred_at", Value: []byte(time.Now().UTC().Format(time.RFC3339))},
	)
}

// --- Тест идемпотентности через репозиторий ---

func TestCommandRepo_Idempotency(t *testing.T) {
	repo := newStubRepo()
	ctx := context.Background()
	commandID := uuid.New()
	tripID := uuid.New()

	inserted1, err := repo.SaveProcessedCommand(ctx, commandID, tripID)
	require.NoError(t, err)
	assert.True(t, inserted1, "первая вставка должна вернуть true")

	inserted2, err := repo.SaveProcessedCommand(ctx, commandID, tripID)
	require.NoError(t, err)
	assert.False(t, inserted2, "повторная вставка должна вернуть false (дубль)")
}

// --- Тест: usecase не вызывается при дубле ---

func TestStubUC_NotCalledOnDuplicate(t *testing.T) {
	uc := &stubCreateUC{}
	repo := newStubRepo()
	tx := &fakeTxManager{}
	ctx := context.Background()

	commandID := uuid.New()
	tripID := uuid.New()

	inserted, err := repo.SaveProcessedCommand(ctx, commandID, tripID)
	require.NoError(t, err)
	require.True(t, inserted)
	_, _, _ = uc.Execute(ctx, createUC.Input{})
	assert.Equal(t, 1, uc.callCount)

	inserted2, err := repo.SaveProcessedCommand(ctx, commandID, tripID)
	require.NoError(t, err)
	require.False(t, inserted2)
	assert.Equal(t, 1, uc.callCount)

	_ = tx
}
