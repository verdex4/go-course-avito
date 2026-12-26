package save

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	tripv1 "github.com/verdex4/go-course-avito/internal/generated/trip/v1"
	grpcconvert "github.com/verdex4/go-course-avito/internal/grpc/trip/convert"
	tripstatus "github.com/verdex4/go-course-avito/internal/grpc/trip/status"
	"github.com/verdex4/go-course-avito/internal/model"
	saveUC "github.com/verdex4/go-course-avito/internal/usecase/trip/position/save"
)

type Handler struct {
	uc  positionUseCase
	hub positionHub
}

func New(uc positionUseCase) *Handler {
	return &Handler{uc: uc}
}

func NewWithHub(uc positionUseCase, hub positionHub) *Handler {
	return &Handler{uc: uc, hub: hub}
}

func (h *Handler) AddPosition(
	ctx context.Context,
	req *tripv1.AddPositionRequest,
) (*tripv1.Position, error) {
	if req.TripId == "" {
		return nil, status.Error(codes.InvalidArgument, "trip_id is required")
	}
	if req.Coordinates == nil {
		return nil, status.Error(codes.InvalidArgument, "coordinates are required")
	}
	if req.RecordedAt == nil {
		return nil, status.Error(codes.InvalidArgument, "recorded_at is required")
	}

	tripID, err := uuid.Parse(req.TripId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid trip_id format")
	}

	in := saveUC.Input{
		TripID: tripID,
		Coordinates: model.Coordinates{
			Latitude:  req.Coordinates.Latitude,
			Longitude: req.Coordinates.Longitude,
		},
		RecordedAt: req.RecordedAt.AsTime(),
	}

	pos, err := h.uc.Execute(ctx, in)
	if err != nil {
		return nil, tripstatus.From(err)
	}

	if h.hub != nil {
		h.hub.Publish(tripID, pos)
	}

	return grpcconvert.ToPositionProto(pos), nil
}
