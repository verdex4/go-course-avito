package get_test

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
	"github.com/verdex4/go-course-avito/internal/grpc/trip/get"
	"github.com/verdex4/go-course-avito/internal/model"
)

type mockGetUC struct {
	fn func(ctx context.Context, id uuid.UUID) (*model.Trip, error)
}

func (m *mockGetUC) Execute(ctx context.Context, id uuid.UUID) (*model.Trip, error) {
	return m.fn(ctx, id)
}

func TestGetTripHandler_Success(t *testing.T) {
	id := uuid.New()
	returnedTrip := &model.Trip{ID: id, Status: model.TripStatusActive}
	uc := &mockGetUC{fn: func(_ context.Context, _ uuid.UUID) (*model.Trip, error) {
		return returnedTrip, nil
	}}

	h := get.New(uc)
	resp, err := h.GetTrip(context.Background(), &tripv1.GetTripRequest{TripId: id.String()})

	require.NoError(t, err)
	assert.Equal(t, id.String(), resp.TripId)
}

func TestGetTripHandler_EmptyID(t *testing.T) {
	h := get.New(&mockGetUC{})
	_, err := h.GetTrip(context.Background(), &tripv1.GetTripRequest{TripId: ""})

	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestGetTripHandler_InvalidUUID(t *testing.T) {
	h := get.New(&mockGetUC{})
	_, err := h.GetTrip(context.Background(), &tripv1.GetTripRequest{TripId: "not-a-uuid"})

	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestGetTripHandler_NotFound(t *testing.T) {
	uc := &mockGetUC{fn: func(_ context.Context, _ uuid.UUID) (*model.Trip, error) {
		return nil, trip.ErrTripNotFound
	}}
	h := get.New(uc)
	_, err := h.GetTrip(context.Background(), &tripv1.GetTripRequest{TripId: uuid.New().String()})

	require.Error(t, err)
	assert.Equal(t, codes.NotFound, status.Code(err))
}

func TestGetTripHandler_InternalError(t *testing.T) {
	uc := &mockGetUC{fn: func(_ context.Context, _ uuid.UUID) (*model.Trip, error) {
		return nil, errors.New("db error")
	}}
	h := get.New(uc)
	_, err := h.GetTrip(context.Background(), &tripv1.GetTripRequest{TripId: uuid.New().String()})

	require.Error(t, err)
	assert.Equal(t, codes.Internal, status.Code(err))
}
