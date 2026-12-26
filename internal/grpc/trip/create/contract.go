package create

import (
	"context"

	"github.com/verdex4/go-course-avito/internal/model"
	createUC "github.com/verdex4/go-course-avito/internal/usecase/trip/create"
)

type tripUseCase interface {
	Execute(ctx context.Context, in createUC.Input) (*model.Trip, bool, error)
}

type tripUseCase_Input = createUC.Input
