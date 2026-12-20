package finish

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	tripv1 "github.com/verdex4/go-course-avito/internal/generated/trip/v1"
	grpcconvert "github.com/verdex4/go-course-avito/internal/grpc/trip/convert"
	tripstatus "github.com/verdex4/go-course-avito/internal/grpc/trip/status"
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
		return nil, tripstatus.From(err)
	}

	if h.hub != nil {
		h.hub.CloseTrip(tripID)
	}

	return grpcconvert.ToTripProto(trip), nil
}
