package finish

import (
	"context"

	"github.com/google/uuid"

	"github.com/verdex4/go-course-avito/internal/model"
)

//go:generate mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}_test

type (
	tripRepository interface {
		Save(ctx context.Context, trip *model.Trip) error
		Get(ctx context.Context, id uuid.UUID) (*model.Trip, error)
		UpdateIfActive(ctx context.Context, trip *model.Trip) error
	}
	txManager interface {
		Do(ctx context.Context, fn func(ctx context.Context) error) error
	}
	metrics interface {
		AddTripFinished(ctx context.Context, n int64)
	}
	eventPublisher interface {
		PublishTripCompleted(ctx context.Context, trip *model.Trip) error
	}
)

type UseCase struct {
	repo      tripRepository
	tx        txManager
	metrics   metrics
	publisher eventPublisher
}

func New(repo tripRepository, tx txManager, m metrics) *UseCase {
	return &UseCase{repo: repo, tx: tx, metrics: m}
}

func NewWithPublisher(repo tripRepository, tx txManager, m metrics, publisher eventPublisher) *UseCase {
	return &UseCase{repo: repo, tx: tx, metrics: m, publisher: publisher}
}
