package save

import (
	"context"

	"github.com/google/uuid"

	"github.com/verdex4/go-course-avito/internal/model"
	saveUC "github.com/verdex4/go-course-avito/internal/usecase/trip/position/save"
)

type positionUseCase interface {
	Execute(ctx context.Context, in saveUC.Input) (*model.TripPosition, error)
}

type positionHub interface {
	Publish(tripID uuid.UUID, pos *model.TripPosition)
}
