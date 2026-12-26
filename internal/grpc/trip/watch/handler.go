package watch

import (
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	tripv1 "github.com/verdex4/go-course-avito/internal/generated/trip/v1"
	grpcconvert "github.com/verdex4/go-course-avito/internal/grpc/trip/convert"
	"github.com/verdex4/go-course-avito/internal/grpc/trip/positions"
	"github.com/verdex4/go-course-avito/internal/model"
)

const watchBufSize = 32

type Handler struct {
	hub *positions.Hub
}

func New(hub *positions.Hub) *Handler {
	return &Handler{hub: hub}
}

func (h *Handler) WatchTripPositions(
	req *tripv1.WatchTripPositionsRequest,
	stream tripv1.TripService_WatchTripPositionsServer,
) error {
	if req.TripId == "" {
		return status.Error(codes.InvalidArgument, "trip_id is required")
	}

	tripID, err := uuid.Parse(req.TripId)
	if err != nil {
		return status.Error(codes.InvalidArgument, "invalid trip_id format")
	}

	ch, unsubscribe := h.hub.Subscribe(tripID, watchBufSize)
	defer unsubscribe()

	for {
		select {
		case pos, ok := <-ch:
			if !ok {
				return nil
			}
			if err := stream.Send(toProto(pos)); err != nil {
				return err
			}
		case <-stream.Context().Done():
			return nil
		}
	}
}

func toProto(pos *model.TripPosition) *tripv1.Position {
	return grpcconvert.ToPositionProto(pos)
}
