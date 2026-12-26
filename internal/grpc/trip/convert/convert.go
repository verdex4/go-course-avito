package convert

import (
	"time"

	timestamppb "google.golang.org/protobuf/types/known/timestamppb"

	tripv1 "github.com/verdex4/go-course-avito/internal/generated/trip/v1"
	"github.com/verdex4/go-course-avito/internal/model"
)

func ToTripProto(mTrip *model.Trip) *tripv1.Trip {
	if mTrip == nil {
		return nil
	}

	return &tripv1.Trip{
		TripId:         mTrip.ID.String(),
		UserId:         mTrip.UserID.String(),
		DriverId:       mTrip.DriverID.String(),
		StartPoint:     toCoordinates(mTrip.StartPoint),
		EndPoint:       toCoordinates(mTrip.EndPoint),
		Price:          mTrip.Price,
		Status:         mapStatus(mTrip.Status),
		StartedAt:      toTimestampVal(mTrip.StartedAt),
		FinishedAt:     toTimestampPtr(mTrip.FinishedAt),
		LastPositionAt: toTimestampPtr(mTrip.LastPositionAt),
	}
}

func ToPositionProto(mPos *model.TripPosition) *tripv1.Position {
	if mPos == nil {
		return nil
	}

	return &tripv1.Position{
		Id:          mPos.ID,
		TripId:      mPos.TripID.String(),
		Coordinates: toCoordinates(mPos.Coordinates),
		RecordedAt:  toTimestampVal(mPos.RecordedAt),
	}
}

func ToPositionProtoSlice(mPositions []*model.TripPosition) []*tripv1.Position {
	if mPositions == nil {
		return nil
	}
	protoPositions := make([]*tripv1.Position, len(mPositions))
	for i, pos := range mPositions {
		protoPositions[i] = ToPositionProto(pos)
	}
	return protoPositions
}

func toCoordinates(coords model.Coordinates) *tripv1.Coordinates {
	return &tripv1.Coordinates{
		Latitude:  coords.Latitude,
		Longitude: coords.Longitude,
	}
}

func mapStatus(status model.TripStatus) tripv1.TripStatus {
	switch status {
	case model.TripStatusActive:
		return tripv1.TripStatus_TRIP_STATUS_ACTIVE
	case model.TripStatusCompleted:
		return tripv1.TripStatus_TRIP_STATUS_COMPLETED
	default:
		return tripv1.TripStatus_TRIP_STATUS_UNSPECIFIED
	}
}

func toTimestampPtr(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(*t)
}

func toTimestampVal(t time.Time) *timestamppb.Timestamp {
	return timestamppb.New(t)
}
