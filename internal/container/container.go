package container

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthv1 "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	"github.com/sonncat/template/api"
	"github.com/sonncat/template/internal/config"
	"github.com/sonncat/template/internal/consumer/tripcommands"
	"github.com/sonncat/template/internal/gateway/push"
	tripv1 "github.com/sonncat/template/internal/generated/trip/v1"
	grpcmiddleware "github.com/sonncat/template/internal/grpc/middleware"
	grpctrip "github.com/sonncat/template/internal/grpc/trip"
	grpcaddposition "github.com/sonncat/template/internal/grpc/trip/addposition"
	grpccreate "github.com/sonncat/template/internal/grpc/trip/create"
	grpcfinish "github.com/sonncat/template/internal/grpc/trip/finish"
	grpcget "github.com/sonncat/template/internal/grpc/trip/get"
	grpclistpositions "github.com/sonncat/template/internal/grpc/trip/listpositions"
	"github.com/sonncat/template/internal/http/middleware"
	positiontransport "github.com/sonncat/template/internal/http/position"
	"github.com/sonncat/template/internal/infra/kafka"
	"github.com/sonncat/template/internal/infra/postgres"
	"github.com/sonncat/template/internal/infra/postgres/transaction"
	"github.com/sonncat/template/internal/infra/telemetry"
	"github.com/sonncat/template/internal/repository/trip"
	"github.com/sonncat/template/internal/service/tripcommand"
	"github.com/sonncat/template/internal/service/tripfinish"
	httptransport "github.com/sonncat/template/internal/transport/http"
	listpositions "github.com/sonncat/template/internal/usecase/position/list"
	saveposition "github.com/sonncat/template/internal/usecase/position/save"
	createtrip "github.com/sonncat/template/internal/usecase/trip/create"
	finishtrip "github.com/sonncat/template/internal/usecase/trip/finish"
	gettrip "github.com/sonncat/template/internal/usecase/trip/get"
	"github.com/sonncat/template/internal/worker/positions"
)

//go:generate go tool mockgen -source=container.go -destination=container_mocks_test.go -package=container

type databasePool interface {
	Close()
}

type telemetryProviders interface {
	Shutdown(ctx context.Context) error
}

type positionWorkers interface {
	Stop(ctx context.Context) error
	Cancel()
}

type pushCloser interface {
	Close()
}

// Container хранит собранный HTTP-обработчик и ресурсы приложения
type Container struct {
	Handler    http.Handler
	GRPCServer *grpc.Server
	pool       databasePool
	telemetry  telemetryProviders

	scannerCancel context.CancelFunc
	scannerDone   chan struct{}
	workers       positionWorkers
	pushClient    pushCloser
	eventProducer pushCloser
	consumer      *tripcommands.Consumer
	lagMonitor    pushCloser
}

// New создаёт зависимости приложения и связывает их между собой
func New(ctx context.Context, cfg *config.Config, logger *slog.Logger) (*Container, error) {
	telemetryProviders, err := telemetry.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("initialize telemetry: %w", err)
	}

	connectCtx, cancel := context.WithTimeout(ctx, cfg.DB.ConnectTimeout)
	pool, err := db.NewPool(
		connectCtx,
		cfg.DB,
		telemetryProviders.Tracer,
		telemetryProviders.Meter,
	)
	cancel()
	if err != nil {
		_ = telemetryProviders.Shutdown(ctx)
		return nil, fmt.Errorf("connect to database: %w", err)
	}

	txManager := txmanager.NewPgxTxManager(pool)
	tripsRepo := repository.NewTripsRepository(pool)

	err = telemetry.RegisterActiveTrips(
		telemetryProviders.Meter.Meter("trip-service/trips"),
		tripsRepo,
		cfg.DB.QueryTimeout,
		logger,
	)
	if err != nil {
		_ = telemetryProviders.Shutdown(ctx)
		pool.Close()
		return nil, fmt.Errorf("initialize active trips metric: %w", err)
	}

	tripEvents, err := telemetry.NewTripEvents(
		telemetryProviders.Meter.Meter("trip-service/trips"),
		logger,
	)
	if err != nil {
		_ = telemetryProviders.Shutdown(ctx)
		pool.Close()
		return nil, fmt.Errorf("initialize trip metrics: %w", err)
	}

	eventProducer, err := kafka.NewProducer(
		cfg.BrokerBrokers,
		cfg.TripEventsTopic,
		cfg.BrokerPublishTimeout,
		telemetryProviders.Tracer.Tracer("trip-service/events"),
	)
	if err != nil {
		_ = telemetryProviders.Shutdown(ctx)
		pool.Close()
		return nil, fmt.Errorf("initialize Kafka producer: %w", err)
	}

	producerOwned := false
	defer func() {
		if !producerOwned {
			eventProducer.Close()
		}
	}()

	createTrip := tripEvents.ObserveCreate(createtrip.New(tripsRepo, txManager))
	getTrip := gettrip.New(tripsRepo)

	observedFinish := tripEvents.ObserveFinish(finishtrip.New(tripsRepo, txManager))
	finishTrip, err := tripfinish.New(
		observedFinish,
		eventProducer,
		telemetryProviders.Meter.Meter("trip-service/events"),
		logger,
		cfg.TripEventsTopic,
		cfg.DB.QueryTimeout,
	)
	if err != nil {
		_ = telemetryProviders.Shutdown(ctx)
		pool.Close()
		return nil, fmt.Errorf("initialize trip completion publisher: %w", err)
	}

	handler := httptransport.NewHandler(
		pool,
		createTrip,
		getTrip,
		finishTrip,
		cfg.DB.QueryTimeout,
	)

	scanner := positions.NewScanner(
		tripsRepo,
		cfg.PositionStaleAfter,
		int(cfg.PositionQueueSize),
		logger,
	)

	pushClient, err := push.NewGRPC(
		cfg.PushGRPCAddr,
		cfg.PushRequestTimeout,
		telemetryProviders.Tracer.Tracer("trip-service/push"),
		telemetryProviders.Meter.Meter("trip-service/push"),
	)
	if err != nil {
		_ = telemetryProviders.Shutdown(ctx)
		pool.Close()
		return nil, fmt.Errorf("initialize push gRPC client: %w", err)
	}
	workers := positions.NewWorkerPool(
		ctx,
		scanner,
		pushClient,
		cfg.PushRequestTimeout,
		logger,
	)

	savePosition := saveposition.New(tripsRepo, txManager, time.Now)
	listPositions := listpositions.New(tripsRepo)

	positionHandler := positiontransport.New(
		savePosition,
		listPositions,
		cfg.DB.QueryTimeout,
	)
	positionMetrics, err := telemetry.NewPositionMetrics(
		telemetryProviders.Meter.Meter("trip-service/positions"),
		scanner.QueueSize,
		workers.ActiveWorkers,
	)
	if err != nil {
		_ = telemetryProviders.Shutdown(ctx)
		pool.Close()
		pushClient.Close()
		return nil, fmt.Errorf("initialize position metrics: %w", err)
	}

	scanner.ConfigureRequestCooldown(cfg.PositionCheckInterval, time.Now)
	scanner.SetQueryTimeout(cfg.DB.QueryTimeout)

	scanner.SetObservability(
		positionMetrics,
		telemetryProviders.Tracer.Tracer("trip-service/positions"),
	)

	positionHandler.SetTaskCanceller(scanner)
	positionHandler.SetMetrics(positionMetrics)
	handler.SetPositionHandler(positionHandler)
	grpcHandler := grpctrip.NewServer(
		grpccreate.New(createTrip, cfg.DB.QueryTimeout),
		grpcget.New(getTrip, cfg.DB.QueryTimeout),
		grpcfinish.New(finishTrip),
		grpcaddposition.New(
			savePosition,
			scanner,
			positionMetrics,
			cfg.DB.QueryTimeout,
		),
		grpclistpositions.New(listPositions, cfg.DB.QueryTimeout),
	)

	grpcInterceptor, err := grpcmiddleware.NewUnary(
		logger,
		telemetryProviders.Tracer.Tracer("trip-service/grpc"),
		telemetryProviders.Meter.Meter("trip-service/grpc"),
		cfg.GRPCRequestTimeout,
	)
	if err != nil {
		_ = telemetryProviders.Shutdown(ctx)
		pool.Close()
		pushClient.Close()
		return nil, fmt.Errorf("initialize gRPC interceptor: %w", err)
	}

	grpcServer := grpc.NewServer(
		grpc.ChainUnaryInterceptor(grpcInterceptor),
	)

	tripv1.RegisterTripServiceServer(grpcServer, grpcHandler)

	healthServer := health.NewServer()
	healthv1.RegisterHealthServer(grpcServer, healthServer)
	healthServer.SetServingStatus("", healthv1.HealthCheckResponse_SERVING)
	healthServer.SetServingStatus(
		tripv1.TripService_ServiceDesc.ServiceName,
		healthv1.HealthCheckResponse_SERVING,
	)

	reflection.Register(grpcServer)

	router := chi.NewRouter()

	activeRequests, err := middleware.ActiveRequests(
		telemetryProviders.Meter.Meter("trip-service/http"),
		router,
	)
	if err != nil {
		_ = telemetryProviders.Shutdown(ctx)
		pool.Close()
		pushClient.Close()
		return nil, fmt.Errorf("initialize HTTP metrics: %w", err)
	}

	router.Use(middleware.Logging(logger))
	router.Use(activeRequests)
	router.Use(middleware.Recover(logger))

	api.HandlerWithOptions(handler, api.ChiServerOptions{
		BaseRouter: router,
		ErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"type":"about:blank","title":"Bad Request","status":400,"detail":"invalid path parameters","code":"invalid_request"}`))
		},
	})

	tracedHandler := otelhttp.NewHandler(
		router,
		"HTTP request",
		otelhttp.WithTracerProvider(telemetryProviders.Tracer),
		otelhttp.WithMeterProvider(telemetryProviders.Meter),
	)

	lagMonitor, err := tripcommands.NewLagMonitor(
		cfg.BrokerBrokers, cfg.ConsumerGroup, cfg.TripCommandsTopic, cfg.BrokerPublishTimeout,
		telemetryProviders.Meter.Meter("trip-service/commands"), logger,
	)
	if err != nil {
		grpcServer.Stop()
		pushClient.Close()
		_ = telemetryProviders.Shutdown(ctx)
		pool.Close()
		return nil, fmt.Errorf("initialize consumer lag monitor: %w", err)
	}
	lagOwned := false
	defer func() {
		if !lagOwned {
			lagMonitor.Close()
		}
	}()

	commandService := tripcommand.New(txManager, repository.NewCommandsRepository(pool), createtrip.New(tripsRepo, txManager), tripEvents.TripCreated)
	consumer, err := tripcommands.NewConsumer(
		cfg.BrokerBrokers, cfg.TripCommandsTopic, cfg.ConsumerGroup, cfg.TripCommandsDLQTopic,
		int(cfg.ConsumerWorkers), int(cfg.ConsumerBatchSize), cfg.DB.QueryTimeout, cfg.BrokerPublishTimeout, cfg.ConsumerReconnectInterval,
		commandService, telemetryProviders.Meter.Meter("trip-service/commands"), logger, telemetryProviders.Tracer.Tracer("trip-service/commands"),
	)
	if err != nil {
		grpcServer.Stop()
		pushClient.Close()
		_ = telemetryProviders.Shutdown(ctx)
		pool.Close()
		return nil, fmt.Errorf("initialize commands consumer: %w", err)
	}

	scannerCtx, scannerCancel := context.WithCancel(ctx)
	scannerDone := make(chan struct{})

	workers.Start(int(cfg.PositionWorkers))

	go func() {
		defer close(scannerDone)

		logger.Info("position scanner started")
		defer logger.Info("position scanner stopped")

		ticker := time.NewTicker(cfg.PositionCheckInterval)
		defer ticker.Stop()

		scanner.Run(scannerCtx, ticker.C)
	}()

	consumer.Start(ctx)
	lagOwned = true
	producerOwned = true

	return &Container{
		Handler:       middleware.Recover(logger)(tracedHandler),
		GRPCServer:    grpcServer,
		pool:          pool,
		telemetry:     telemetryProviders,
		scannerCancel: scannerCancel,
		scannerDone:   scannerDone,
		workers:       workers,
		pushClient:    pushClient,
		eventProducer: eventProducer,
		consumer:      consumer,
		lagMonitor:    lagMonitor,
	}, nil
}

// Close останавливает телеметрию и закрывает пул в пределах срока контекста
func (c *Container) Close(ctx context.Context) error {
	var result error

	if c.consumer != nil {
		if err := c.consumer.Stop(ctx); err != nil {
			result = errors.Join(result, fmt.Errorf("stop commands consumer: %w", err))
		}
	}

	c.scannerCancel()

	select {
	case <-c.scannerDone:
		if err := c.workers.Stop(ctx); err != nil {
			result = errors.Join(result, fmt.Errorf("stop position workers: %w", err))
		}

	case <-ctx.Done():
		// Очередь не закрываем, пока сканер ещё может в неё записывать
		c.workers.Cancel()
		result = errors.Join(result, fmt.Errorf("stop position scanner: %w", ctx.Err()))
	}

	c.pushClient.Close()
	if c.eventProducer != nil {
		c.eventProducer.Close()
	}

	if err := c.telemetry.Shutdown(ctx); err != nil {
		result = errors.Join(result, fmt.Errorf("shutdown telemetry: %w", err))
	}
	if c.lagMonitor != nil {
		c.lagMonitor.Close()
	}

	poolClosed := make(chan struct{})

	go func() {
		c.pool.Close()
		close(poolClosed)
	}()

	select {
	case <-poolClosed:
		return result
	case <-ctx.Done():
		return errors.Join(result, fmt.Errorf("close database pool: %w", ctx.Err()))
	}
}
