package finish

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	domaintrip "github.com/verdex4/go-course-avito/internal/domain/trip"
	tripv1 "github.com/verdex4/go-course-avito/internal/generated/trip/v1"
	grpcconvert "github.com/verdex4/go-course-avito/internal/grpc/trip/convert"
)

type Handler struct {
	uc  tripUseCase
	hub tripHub
}

func New(uc tripUseCase) *Handler {
	return &Handler{uc: uc}
}

func NewWithHub(uc tripUseCase, hub tripHub) *Handler {
	return &Handler{uc: uc, hub: hub}
}

func (h *Handler) FinishTrip(
	ctx context.Context,
	req *tripv1.FinishTripRequest,
) (*tripv1.Trip, error) {
	if req.TripId == "" {
		return nil, status.Error(codes.InvalidArgument, "trip_id is required")
	}

	tripID, err := uuid.Parse(req.TripId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid trip_id format")
	}

	trip, err := h.uc.Execute(ctx, tripID)
	if err != nil {
		return nil, mapDomainError(err)
	}

	if h.hub != nil {
		h.hub.CloseTrip(tripID)
	}

	return grpcconvert.ToTripProto(trip), nil
}

func mapDomainError(err error) error {
	switch {
	case domaintrip.IsValidationError(err):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, domaintrip.ErrTripNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, domaintrip.ErrTripCompleted):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, domaintrip.ErrDriverBusy):
		return status.Error(codes.AlreadyExists, err.Error())
	default:
		return status.Error(codes.Internal, "internal error")
	}
}
