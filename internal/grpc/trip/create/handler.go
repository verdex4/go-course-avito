package create

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	domaintrip "github.com/verdex4/go-course-avito/internal/domain/trip"
	tripv1 "github.com/verdex4/go-course-avito/internal/generated/trip/v1"
	grpcconvert "github.com/verdex4/go-course-avito/internal/grpc/trip/convert"
	"github.com/verdex4/go-course-avito/internal/model"
)

type Handler struct {
	uc tripUseCase
}

func New(uc tripUseCase) *Handler {
	return &Handler{uc: uc}
}

func (h *Handler) CreateTrip(
	ctx context.Context,
	req *tripv1.CreateTripRequest,
) (*tripv1.Trip, error) {
	if req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}
	if req.DriverId == "" {
		return nil, status.Error(codes.InvalidArgument, "driver_id is required")
	}
	if req.StartPoint == nil || req.EndPoint == nil {
		return nil, status.Error(codes.InvalidArgument, "start_point and end_point are required")
	}
	if req.Price < 0 {
		return nil, status.Error(codes.InvalidArgument, "price must be non-negative")
	}

	in := inputFromProto(req)

	trip, _, err := h.uc.Execute(ctx, in)
	if err != nil {
		return nil, mapDomainError(err)
	}

	return grpcconvert.ToTripProto(trip), nil
}

func inputFromProto(req *tripv1.CreateTripRequest) tripUseCase_Input {
	userID, _ := uuid.Parse(req.UserId)
	driverID, _ := uuid.Parse(req.DriverId)

	return tripUseCase_Input{
		UserID:   userID,
		DriverID: driverID,
		StartPoint: model.Coordinates{
			Latitude:  req.StartPoint.Latitude,
			Longitude: req.StartPoint.Longitude,
		},
		EndPoint: model.Coordinates{
			Latitude:  req.EndPoint.Latitude,
			Longitude: req.EndPoint.Longitude,
		},
		Price: req.Price,
	}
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
