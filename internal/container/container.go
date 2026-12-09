package container

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/exaring/otelpgx"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/verdex4/go-course-avito/internal/config"
	tripCmdConsumer "github.com/verdex4/go-course-avito/internal/consumer/tripcommands"
	gatewayPush "github.com/verdex4/go-course-avito/internal/gateway/push"
	api "github.com/verdex4/go-course-avito/internal/generated"
	pushv1 "github.com/verdex4/go-course-avito/internal/generated/push/v1"
	grpctrip "github.com/verdex4/go-course-avito/internal/grpc/trip"
	httpMiddleware "github.com/verdex4/go-course-avito/internal/http/middleware"
	createHandler "github.com/verdex4/go-course-avito/internal/http/trip/create"
	finishHandler "github.com/verdex4/go-course-avito/internal/http/trip/finish"
	getHandler "github.com/verdex4/go-course-avito/internal/http/trip/get"
	listPositionHandler "github.com/verdex4/go-course-avito/internal/http/trip/position/list"
	savePositionHandler "github.com/verdex4/go-course-avito/internal/http/trip/position/save"
	kafkaInfra "github.com/verdex4/go-course-avito/internal/infra/kafka"
	"github.com/verdex4/go-course-avito/internal/infra/postgres/transaction"
	"github.com/verdex4/go-course-avito/internal/infra/telemetry"
	repoTrip "github.com/verdex4/go-course-avito/internal/repository/trip"
	createUC "github.com/verdex4/go-course-avito/internal/usecase/trip/create"
	finishUC "github.com/verdex4/go-course-avito/internal/usecase/trip/finish"
	getUC "github.com/verdex4/go-course-avito/internal/usecase/trip/get"
	listPositionUC "github.com/verdex4/go-course-avito/internal/usecase/trip/position/list"
	savePositionUC "github.com/verdex4/go-course-avito/internal/usecase/trip/position/save"
	"github.com/verdex4/go-course-avito/internal/worker/positions"
)

type App struct {
	cfg           *config.Config
	pool          *pgxpool.Pool
	server        *http.Server
	grpcServer    *grpc.Server
	telemetry     *telemetry.Telemetry
	positionsPool *positions.Pool
	producer      *kafkaInfra.Producer
	consumer      *tripCmdConsumer.Consumer
	pushConn      *grpc.ClientConn
}

func New(cfg *config.Config) (*App, error) {
	// Инициализация Telemetry
	tel, err := telemetry.New(context.Background(), cfg.OtelEndpoint, cfg.OtelTracesSampler)
	if err != nil {
		return nil, fmt.Errorf("init telemetry: %w", err)
	}

	// Инициализация БД
	poolConfig, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse db config: %w", err)
	}
	poolConfig.MaxConns = cfg.DatabaseMaxConns
	poolConfig.MinConns = cfg.DatabaseMinConns
	poolConfig.MaxConnLifetime = cfg.DatabaseMaxConnLifetime
	poolConfig.ConnConfig.Tracer = otelpgx.NewTracer()

	ctx, cancel := context.WithTimeout(context.Background(), cfg.DatabaseConnectTimeout)
	defer cancel()

	dbPool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("create db pool: %w", err)
	}

	if err := dbPool.Ping(ctx); err != nil {
		dbPool.Close()
		return nil, fmt.Errorf("ping db: %w", err)
	}
	tel.Logger.Info("database connected successfully")

	// Репозитории и usecases
	txManager := transaction.New(dbPool)
	tripRepo := repoTrip.New(dbPool)

	createUsecase := createUC.New(tripRepo, txManager, tel.Metrics)
	getUsecase := getUC.New(tripRepo)

	// Kafka Producer (для событий о завершении поездки)
	brokers := strings.Split(cfg.BrokerBrokers, ",")
	producer, err := kafkaInfra.NewProducer(brokers, cfg.TripEventsTopic, tel.Logger, tel.Meter)
	if err != nil {
		dbPool.Close()
		return nil, fmt.Errorf("create kafka producer: %w", err)
	}

	finishUsecase := finishUC.NewWithPublisher(tripRepo, txManager, tel.Metrics, producer)

	// gRPC Push Service Gateway
	pushConn, err := grpc.NewClient(cfg.PushGRPCAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		producer.Close()
		dbPool.Close()
		return nil, fmt.Errorf("create push grpc client: %w", err)
	}

	pushClient := pushv1.NewPushServiceClient(pushConn)
	pushGateway := gatewayPush.NewGRPC(pushClient, cfg.PushRequestTimeout, tel.Logger)

	// Worker Pool для координат
	poolCfg := positions.Config{
		CheckInterval:  cfg.PositionCheckInterval,
		StaleAfter:     cfg.PositionStaleAfter,
		Workers:        cfg.PositionWorkers,
		QueueSize:      cfg.PositionQueueSize,
		RequestTimeout: cfg.PushRequestTimeout,
	}
	positionsMetrics := positions.NewMetricsAdapter(tel.Metrics, tel.Meter)
	positionsPool := positions.NewPool(tripRepo, pushGateway, poolCfg, positionsMetrics, tel.Logger)

	// Usecases для координат
	savePositionUsecase := savePositionUC.New(tripRepo, tripRepo, txManager, positionsPool, tel.Metrics)
	listPositionUsecase := listPositionUC.New(tripRepo, tripRepo)

	// HTTP Handlers
	createH := createHandler.New(createUsecase, tel.Logger)
	getH := getHandler.New(getUsecase, tel.Logger)
	finishH := finishHandler.New(finishUsecase, tel.Logger)
	savePositionH := savePositionHandler.New(savePositionUsecase, tel.Logger)
	listPositionH := listPositionHandler.New(listPositionUsecase, tel.Logger)

	// Сборка роутера
	router := chi.NewRouter()
	router.Use(httpMiddleware.Recover(tel.Logger))
	router.Use(httpMiddleware.SetHTTPRoute)
	router.Use(httpMiddleware.TrackActiveRequests(tel.Metrics.ActiveRequests))
	router.Use(httpMiddleware.Logging(tel.Logger))

	apiWrapper := &apiWrapper{
		pool:         dbPool,
		create:       createH,
		get:          getH,
		finish:       finishH,
		savePosition: savePositionH,
		listPosition: listPositionH,
	}

	api.HandlerWithOptions(apiWrapper, api.ChiServerOptions{
		BaseRouter: router,
		BaseURL:    "/api/v1",
		ErrorHandlerFunc: func(rw http.ResponseWriter, r *http.Request, err error) {
			rw.Header().Set("Content-Type", "application/problem+json")
			rw.WriteHeader(http.StatusBadRequest)
			detail := err.Error()
			problem := api.Problem{
				Type:   "about:blank",
				Title:  "Bad Request",
				Status: http.StatusBadRequest,
				Detail: &detail,
			}
			_ = json.NewEncoder(rw).Encode(problem)
		},
	})

	otelHandler := otelhttp.NewHandler(router, "trip-service",
		otelhttp.WithSpanNameFormatter(func(operation string, r *http.Request) string {
			route := chi.RouteContext(r.Context()).RoutePattern()
			if route == "" {
				route = r.URL.Path
			}
			return fmt.Sprintf("%s %s", r.Method, route)
		}),
	)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           otelHandler,
		ReadTimeout:       cfg.HTTPReadTimeout,
		ReadHeaderTimeout: cfg.HTTPReadHeaderTimeout,
		WriteTimeout:      cfg.HTTPWriteTimeout,
		IdleTimeout:       cfg.HTTPIdleTimeout,
	}

	grpcServer, _ := grpctrip.SetupServer(createUsecase, getUsecase, finishUsecase, savePositionUsecase, listPositionUsecase, tel)

	consumer, err := tripCmdConsumer.New(
		brokers, cfg.TripCommandsTopic, cfg.TripCommandsDLQTopic, cfg.ConsumerGroup,
		createUsecase, tripRepo, txManager, tel.Logger, tel.Meter,
	)
	if err != nil {
		producer.Close()
		dbPool.Close()
		_ = pushConn.Close()
		return nil, fmt.Errorf("create kafka consumer: %w", err)
	}

	return &App{
		cfg:           cfg,
		pool:          dbPool,
		server:        srv,
		grpcServer:    grpcServer,
		telemetry:     tel,
		positionsPool: positionsPool,
		producer:      producer,
		consumer:      consumer,
		pushConn:      pushConn,
	}, nil
}

func (a *App) Run(ctx context.Context) error {
	errCh := make(chan error, 1)

	go func() {
		a.telemetry.Logger.Info("starting HTTP server", "addr", a.cfg.HTTPAddr)
		if err := a.server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	// Запускаем gRPC сервер
	go func() {
		lis, err := net.Listen("tcp", a.cfg.GRPCAddr)
		if err != nil {
			errCh <- fmt.Errorf("grpc listen: %w", err)
			return
		}
		a.telemetry.Logger.Info("starting gRPC server", "addr", a.cfg.GRPCAddr)
		if err := a.grpcServer.Serve(lis); err != nil {
			errCh <- fmt.Errorf("grpc serve: %w", err)
		}
	}()

	// Запускаем пул воркеров в отдельной горутине с собственным контекстом
	poolCtx, poolCancel := context.WithCancel(context.Background())
	poolDone := make(chan struct{})
	go func() {
		defer close(poolDone)
		a.positionsPool.Start(poolCtx)
	}()

	// Запускаем Kafka consumer
	consumerCtx, consumerCancel := context.WithCancel(context.Background())
	consumerDone := make(chan struct{})
	go func() {
		defer close(consumerDone)
		a.consumer.Start(consumerCtx)
	}()

	select {
	case err := <-errCh:
		poolCancel()
		consumerCancel()
		<-poolDone
		<-consumerDone
		return fmt.Errorf("server error: %w", err)
	case <-ctx.Done():
		a.telemetry.Logger.Info("received shutdown signal")
	}

	return a.shutdown(poolCancel, poolDone, consumerCancel, consumerDone)
}

func (a *App) shutdown(
	poolCancel context.CancelFunc, poolDone <-chan struct{},
	consumerCancel context.CancelFunc, consumerDone <-chan struct{},
) error {
	shutdownCtx, cancel := context.WithTimeout(context.Background(), a.cfg.ShutdownTimeout)
	defer cancel()

	slog.Info("shutting down server", "timeout", a.cfg.ShutdownTimeout)

	if err := a.server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("server shutdown failed: %w", err)
	}

	a.grpcServer.GracefulStop()

	poolCancel()
	select {
	case <-poolDone:
	case <-shutdownCtx.Done():
		slog.Warn("positions pool did not stop in time")
	}

	consumerCancel()
	select {
	case <-consumerDone:
	case <-shutdownCtx.Done():
		slog.Warn("kafka consumer did not stop in time")
	}
	a.consumer.Close()

	a.producer.Close()

	if err := a.pushConn.Close(); err != nil {
		a.telemetry.Logger.Error("push grpc conn close failed", "error", err)
	}

	if err := a.telemetry.Shutdown(shutdownCtx); err != nil {
		a.telemetry.Logger.Error("telemetry shutdown failed", "error", err)
	}

	a.pool.Close()
	a.telemetry.Logger.Info("gracefully stopped")
	return nil
}

type apiWrapper struct {
	api.Unimplemented
	pool         *pgxpool.Pool
	create       *createHandler.Handler
	get          *getHandler.Handler
	finish       *finishHandler.Handler
	savePosition *savePositionHandler.Handler
	listPosition *listPositionHandler.Handler
}

func (w *apiWrapper) CreateTrip(rw http.ResponseWriter, r *http.Request, params api.CreateTripParams) {
	w.create.Handle(rw, r, params)
}

func (w *apiWrapper) GetTrip(rw http.ResponseWriter, r *http.Request, tripId api.TripId) {
	w.get.Handle(rw, r, tripId)
}

func (w *apiWrapper) FinishTrip(rw http.ResponseWriter, r *http.Request, tripId api.TripId) {
	w.finish.Handle(rw, r, tripId)
}

func (w *apiWrapper) CreateTripPosition(rw http.ResponseWriter, r *http.Request, tripId api.TripId) {
	w.savePosition.Handle(rw, r, tripId)
}

func (w *apiWrapper) ListTripPositions(rw http.ResponseWriter, r *http.Request, tripId api.TripId) {
	w.listPosition.Handle(rw, r, tripId)
}

func (w *apiWrapper) Health(rw http.ResponseWriter, r *http.Request) {
	rw.Header().Set("Content-Type", "application/json")
	rw.WriteHeader(http.StatusOK)
	_, _ = rw.Write([]byte(`{"status":"ok"}`))
}

func (w *apiWrapper) Ready(rw http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	rw.Header().Set("Content-Type", "application/json")
	if err := w.pool.Ping(ctx); err != nil {
		rw.WriteHeader(http.StatusServiceUnavailable)
		_, _ = rw.Write([]byte(`{"status":"unavailable"}`))
		return
	}

	rw.WriteHeader(http.StatusOK)
	_, _ = rw.Write([]byte(`{"status":"ok"}`))
}
