package convert_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/verdex4/go-course-avito/internal/grpc/trip/convert"
	"github.com/verdex4/go-course-avito/internal/model"
)

func TestToTripProto_FullTrip(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	finished := now.Add(10 * time.Minute)

	m := &model.Trip{
		ID:         uuid.New(),
		UserID:     uuid.New(),
		DriverID:   uuid.New(),
		StartPoint: model.Coordinates{Latitude: 59.9, Longitude: 30.3},
		EndPoint:   model.Coordinates{Latitude: 59.8, Longitude: 30.4},
		Price:      1500,
		Status:     model.TripStatusCompleted,
		StartedAt:  now,
		FinishedAt: &finished,
	}

	p := convert.ToTripProto(m)

	require.NotNil(t, p)
	assert.Equal(t, m.ID.String(), p.TripId)
	assert.Equal(t, m.UserID.String(), p.UserId)
	assert.Equal(t, m.DriverID.String(), p.DriverId)
	assert.Equal(t, m.Price, p.Price)
	assert.Equal(t, m.StartPoint.Latitude, p.StartPoint.Latitude)
	assert.Equal(t, m.EndPoint.Longitude, p.EndPoint.Longitude)
	assert.NotNil(t, p.FinishedAt)
	assert.WithinDuration(t, finished, p.FinishedAt.AsTime(), time.Second)
}

func TestToTripProto_Nil(t *testing.T) {
	assert.Nil(t, convert.ToTripProto(nil))
}

func TestToTripProto_NilFinishedAt(t *testing.T) {
	m := &model.Trip{
		ID:        uuid.New(),
		UserID:    uuid.New(),
		DriverID:  uuid.New(),
		Status:    model.TripStatusActive,
		StartedAt: time.Now().UTC(),
	}

	p := convert.ToTripProto(m)

	require.NotNil(t, p)
	assert.Nil(t, p.FinishedAt)
}

func TestToPositionProto_Full(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	pos := &model.TripPosition{
		ID:          42,
		TripID:      uuid.New(),
		Coordinates: model.Coordinates{Latitude: 55.75, Longitude: 37.62},
		RecordedAt:  now,
	}

	p := convert.ToPositionProto(pos)

	require.NotNil(t, p)
	assert.Equal(t, int64(42), p.Id)
	assert.Equal(t, pos.TripID.String(), p.TripId)
	assert.Equal(t, pos.Coordinates.Latitude, p.Coordinates.Latitude)
	assert.WithinDuration(t, now, p.RecordedAt.AsTime(), time.Second)
}

func TestToPositionProto_Nil(t *testing.T) {
	assert.Nil(t, convert.ToPositionProto(nil))
}

func TestToPositionProtoSlice_Empty(t *testing.T) {
	assert.Nil(t, convert.ToPositionProtoSlice(nil))
	assert.Empty(t, convert.ToPositionProtoSlice([]*model.TripPosition{}))
}

func TestToPositionProtoSlice_Multiple(t *testing.T) {
	positions := []*model.TripPosition{
		{ID: 1, TripID: uuid.New(), RecordedAt: time.Now()},
		{ID: 2, TripID: uuid.New(), RecordedAt: time.Now()},
	}

	result := convert.ToPositionProtoSlice(positions)

	require.Len(t, result, 2)
	assert.Equal(t, int64(1), result[0].Id)
	assert.Equal(t, int64(2), result[1].Id)
}
