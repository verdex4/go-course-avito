package finish_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verdex4/go-course-avito/internal/domain/trip"
	tripv1 "github.com/verdex4/go-course-avito/internal/generated/trip/v1"
	"github.com/verdex4/go-course-avito/internal/grpc/trip/finish"
	"github.com/verdex4/go-course-avito/internal/model"
)

type mockFinishUC struct {
	fn func(ctx context.Context, id uuid.UUID) (*model.Trip, error)
}

func (m *mockFinishUC) Execute(ctx context.Context, id uuid.UUID) (*model.Trip, error) {
	return m.fn(ctx, id)
}

func TestFinishTripHandler_Success(t *testing.T) {
	id := uuid.New()
	returnedTrip := &model.Trip{ID: id, Status: model.TripStatusCompleted}
	uc := &mockFinishUC{fn: func(_ context.Context, _ uuid.UUID) (*model.Trip, error) {
		return returnedTrip, nil
	}}

	h := finish.New(uc)
	resp, err := h.FinishTrip(context.Background(), &tripv1.FinishTripRequest{TripId: id.String()})

	require.NoError(t, err)
	assert.Equal(t, id.String(), resp.TripId)
	assert.Equal(t, tripv1.TripStatus_TRIP_STATUS_COMPLETED, resp.Status)
}

func TestFinishTripHandler_EmptyID(t *testing.T) {
	h := finish.New(&mockFinishUC{})
	_, err := h.FinishTrip(context.Background(), &tripv1.FinishTripRequest{TripId: ""})

	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestFinishTripHandler_InvalidUUID(t *testing.T) {
	h := finish.New(&mockFinishUC{})
	_, err := h.FinishTrip(context.Background(), &tripv1.FinishTripRequest{TripId: "bad"})

	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestFinishTripHandler_NotFound(t *testing.T) {
	uc := &mockFinishUC{fn: func(_ context.Context, _ uuid.UUID) (*model.Trip, error) {
		return nil, trip.ErrTripNotFound
	}}
	h := finish.New(uc)
	_, err := h.FinishTrip(context.Background(), &tripv1.FinishTripRequest{TripId: uuid.New().String()})

	require.Error(t, err)
	assert.Equal(t, codes.NotFound, status.Code(err))
}

func TestFinishTripHandler_AlreadyCompleted(t *testing.T) {
	uc := &mockFinishUC{fn: func(_ context.Context, _ uuid.UUID) (*model.Trip, error) {
		return nil, trip.ErrTripCompleted
	}}
	h := finish.New(uc)
	_, err := h.FinishTrip(context.Background(), &tripv1.FinishTripRequest{TripId: uuid.New().String()})

	require.Error(t, err)
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))
}

func TestFinishTripHandler_InternalError(t *testing.T) {
	uc := &mockFinishUC{fn: func(_ context.Context, _ uuid.UUID) (*model.Trip, error) {
		return nil, errors.New("unexpected")
	}}
	h := finish.New(uc)
	_, err := h.FinishTrip(context.Background(), &tripv1.FinishTripRequest{TripId: uuid.New().String()})

	require.Error(t, err)
	assert.Equal(t, codes.Internal, status.Code(err))
}
