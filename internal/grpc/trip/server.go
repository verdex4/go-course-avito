package trip

import (
	"context"
	"errors"
	"log/slog"

	"github.com/grpc-ecosystem/go-grpc-middleware/v2/interceptors/logging"
	"github.com/grpc-ecosystem/go-grpc-middleware/v2/interceptors/recovery"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"

	domaintrip "github.com/verdex4/go-course-avito/internal/domain/trip"
	tripv1 "github.com/verdex4/go-course-avito/internal/generated/trip/v1"
	grpcCreate "github.com/verdex4/go-course-avito/internal/grpc/trip/create"
	grpcFinish "github.com/verdex4/go-course-avito/internal/grpc/trip/finish"
	grpcGet "github.com/verdex4/go-course-avito/internal/grpc/trip/get"
	grpcPositionList "github.com/verdex4/go-course-avito/internal/grpc/trip/position/list"
	grpcPositionSave "github.com/verdex4/go-course-avito/internal/grpc/trip/position/save"
	"github.com/verdex4/go-course-avito/internal/grpc/trip/positions"
	grpcWatch "github.com/verdex4/go-course-avito/internal/grpc/trip/watch"
	"github.com/verdex4/go-course-avito/internal/infra/telemetry"
	createUC "github.com/verdex4/go-course-avito/internal/usecase/trip/create"
	finishUC "github.com/verdex4/go-course-avito/internal/usecase/trip/finish"
	getUC "github.com/verdex4/go-course-avito/internal/usecase/trip/get"
	listPositionUC "github.com/verdex4/go-course-avito/internal/usecase/trip/position/list"
	savePositionUC "github.com/verdex4/go-course-avito/internal/usecase/trip/position/save"
)

type TripServiceServer struct {
	tripv1.UnimplementedTripServiceServer
	createHandler       *grpcCreate.Handler
	getHandler          *grpcGet.Handler
	finishHandler       *grpcFinish.Handler
	savePositionHandler *grpcPositionSave.Handler
	listPositionHandler *grpcPositionList.Handler
	watchHandler        *grpcWatch.Handler
}

func NewTripServiceServer(
	createUsecase *createUC.UseCase,
	getUsecase *getUC.UseCase,
	finishUsecase *finishUC.UseCase,
	savePositionUsecase *savePositionUC.UseCase,
	listPositionUsecase *listPositionUC.UseCase,
	hub *positions.Hub,
) *TripServiceServer {
	return &TripServiceServer{
		createHandler:       grpcCreate.New(createUsecase),
		getHandler:          grpcGet.New(getUsecase),
		finishHandler:       grpcFinish.NewWithHub(finishUsecase, hub),
		savePositionHandler: grpcPositionSave.NewWithHub(savePositionUsecase, hub),
		listPositionHandler: grpcPositionList.New(listPositionUsecase),
		watchHandler:        grpcWatch.New(hub),
	}
}

func (s *TripServiceServer) CreateTrip(ctx context.Context, req *tripv1.CreateTripRequest) (*tripv1.Trip, error) {
	return s.createHandler.CreateTrip(ctx, req)
}

func (s *TripServiceServer) GetTrip(ctx context.Context, req *tripv1.GetTripRequest) (*tripv1.Trip, error) {
	return s.getHandler.GetTrip(ctx, req)
}

func (s *TripServiceServer) FinishTrip(ctx context.Context, req *tripv1.FinishTripRequest) (*tripv1.Trip, error) {
	return s.finishHandler.FinishTrip(ctx, req)
}

func (s *TripServiceServer) AddPosition(ctx context.Context, req *tripv1.AddPositionRequest) (*tripv1.Position, error) {
	return s.savePositionHandler.AddPosition(ctx, req)
}

func (s *TripServiceServer) ListPositions(ctx context.Context, req *tripv1.ListPositionsRequest) (*tripv1.ListPositionsResponse, error) {
	return s.listPositionHandler.ListPositions(ctx, req)
}

func (s *TripServiceServer) WatchTripPositions(req *tripv1.WatchTripPositionsRequest, stream tripv1.TripService_WatchTripPositionsServer) error {
	return s.watchHandler.WatchTripPositions(req, stream)
}

func StatusFrom(err error) error {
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

func SetupServer(
	createUsecase *createUC.UseCase,
	getUsecase *getUC.UseCase,
	finishUsecase *finishUC.UseCase,
	savePositionUsecase *savePositionUC.UseCase,
	listPositionUsecase *listPositionUC.UseCase,
	tpb *telemetry.Telemetry,
) (*grpc.Server, *positions.Hub) {
	hub := positions.NewHub()

	grpcServer := grpc.NewServer(
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.ChainUnaryInterceptor(
			recovery.UnaryServerInterceptor(),
			logging.UnaryServerInterceptor(interceptorLogger(tpb.Logger)),
		),
		grpc.ChainStreamInterceptor(
			recovery.StreamServerInterceptor(),
			logging.StreamServerInterceptor(interceptorLogger(tpb.Logger)),
		),
	)

	svc := NewTripServiceServer(
		createUsecase, getUsecase, finishUsecase,
		savePositionUsecase, listPositionUsecase,
		hub,
	)
	tripv1.RegisterTripServiceServer(grpcServer, svc)

	h := health.NewServer()
	healthpb.RegisterHealthServer(grpcServer, h)
	reflection.Register(grpcServer)

	return grpcServer, hub
}

func interceptorLogger(l *slog.Logger) logging.Logger {
	return logging.LoggerFunc(func(ctx context.Context, lvl logging.Level, msg string, fields ...any) {
		switch lvl {
		case logging.LevelDebug:
			l.DebugContext(ctx, msg, fields...)
		case logging.LevelInfo:
			l.InfoContext(ctx, msg, fields...)
		case logging.LevelWarn:
			l.WarnContext(ctx, msg, fields...)
		case logging.LevelError:
			l.ErrorContext(ctx, msg, fields...)
		}
	})
}
