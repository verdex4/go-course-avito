package create_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verdex4/go-course-avito/internal/domain/trip"
	tripv1 "github.com/verdex4/go-course-avito/internal/generated/trip/v1"
	"github.com/verdex4/go-course-avito/internal/grpc/trip/create"
	"github.com/verdex4/go-course-avito/internal/model"
	createUC "github.com/verdex4/go-course-avito/internal/usecase/trip/create"
)

type mockCreateUC struct {
	fn func(ctx context.Context, in createUC.Input) (*model.Trip, bool, error)
}

func (m *mockCreateUC) Execute(ctx context.Context, in createUC.Input) (*model.Trip, bool, error) {
	return m.fn(ctx, in)
}

func validRequest() *tripv1.CreateTripRequest {
	return &tripv1.CreateTripRequest{
		UserId:     uuid.New().String(),
		DriverId:   uuid.New().String(),
		StartPoint: &tripv1.Coordinates{Latitude: 59.9, Longitude: 30.3},
		EndPoint:   &tripv1.Coordinates{Latitude: 59.8, Longitude: 30.4},
		Price:      1000,
	}
}

func TestCreateTripHandler_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	returnedTrip := &model.Trip{ID: uuid.New(), Status: model.TripStatusActive}
	uc := &mockCreateUC{fn: func(_ context.Context, _ createUC.Input) (*model.Trip, bool, error) {
		return returnedTrip, true, nil
	}}

	h := create.New(uc)
	resp, err := h.CreateTrip(context.Background(), validRequest())

	require.NoError(t, err)
	assert.Equal(t, returnedTrip.ID.String(), resp.TripId)
}

func TestCreateTripHandler_MissingUserID(t *testing.T) {
	req := validRequest()
	req.UserId = ""
	h := create.New(&mockCreateUC{})

	_, err := h.CreateTrip(context.Background(), req)

	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestCreateTripHandler_MissingDriverID(t *testing.T) {
	req := validRequest()
	req.DriverId = ""
	h := create.New(&mockCreateUC{})

	_, err := h.CreateTrip(context.Background(), req)

	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestCreateTripHandler_MissingPoints(t *testing.T) {
	req := validRequest()
	req.StartPoint = nil
	h := create.New(&mockCreateUC{})

	_, err := h.CreateTrip(context.Background(), req)

	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestCreateTripHandler_ValidationError(t *testing.T) {
	uc := &mockCreateUC{fn: func(_ context.Context, _ createUC.Input) (*model.Trip, bool, error) {
		return nil, false, &trip.ValidationError{Field: "price", Message: "must be positive"}
	}}
	h := create.New(uc)

	_, err := h.CreateTrip(context.Background(), validRequest())

	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestCreateTripHandler_DriverBusy(t *testing.T) {
	uc := &mockCreateUC{fn: func(_ context.Context, _ createUC.Input) (*model.Trip, bool, error) {
		return nil, false, trip.ErrDriverBusy
	}}
	h := create.New(uc)

	_, err := h.CreateTrip(context.Background(), validRequest())

	require.Error(t, err)
	assert.Equal(t, codes.AlreadyExists, status.Code(err))
}

func TestCreateTripHandler_InternalError(t *testing.T) {
	uc := &mockCreateUC{fn: func(_ context.Context, _ createUC.Input) (*model.Trip, bool, error) {
		return nil, false, errors.New("db down")
	}}
	h := create.New(uc)

	_, err := h.CreateTrip(context.Background(), validRequest())

	require.Error(t, err)
	assert.Equal(t, codes.Internal, status.Code(err))
}
