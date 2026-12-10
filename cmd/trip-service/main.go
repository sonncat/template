package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"google.golang.org/grpc"

	"github.com/sonncat/template/internal/config"
	"github.com/sonncat/template/internal/container"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	var logLevel slog.Level
	if err := logLevel.UnmarshalText([]byte(cfg.LogLevel)); err != nil {
		log.Fatalf("invalid LOG_LEVEL: %v", err)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: logLevel,
	})).With("service", "trip-service")

	appCtx, appCancel := context.WithCancel(context.Background())

	app, err := container.New(appCtx, cfg, logger)
	if err != nil {
		logger.Error("initialize application", "error", err)
		appCancel()
		os.Exit(1)
	}

	grpcListener, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		logger.Error("listen for gRPC", "address", cfg.GRPCAddr, "error", err)

		cleanupCtx, cleanupCancel := context.WithTimeout(
			context.Background(),
			cfg.ShutdownTimeout,
		)
		if closeErr := app.Close(cleanupCtx); closeErr != nil {
			logger.Error("close application", "error", closeErr)
		}
		cleanupCancel()
		appCancel()
		os.Exit(1)
	}

	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           app.Handler,
		ReadTimeout:       cfg.HTTPReadTimeout,
		ReadHeaderTimeout: cfg.HTTPHeaderTimeout,
		WriteTimeout:      cfg.HTTPWriteTimeout,
		IdleTimeout:       cfg.HTTPIdleTimeout,
	}

	serverErrors := make(chan error, 2)

	go func() {
		logger.Info("HTTP server listening", "address", cfg.HTTPAddr)

		if serveErr := httpServer.ListenAndServe(); serveErr != nil &&
			!errors.Is(serveErr, http.ErrServerClosed) {
			serverErrors <- fmt.Errorf("HTTP server: %w", serveErr)
		}
	}()

	go func() {
		logger.Info("gRPC server listening", "address", cfg.GRPCAddr)

		if serveErr := app.GRPCServer.Serve(grpcListener); serveErr != nil &&
			!errors.Is(serveErr, grpc.ErrServerStopped) {
			serverErrors <- fmt.Errorf("gRPC server: %w", serveErr)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	exitCode := 0

	select {
	case <-stop:
		logger.Info("shutdown signal received")
	case serveErr := <-serverErrors:
		logger.Error("server error", "error", serveErr)
		exitCode = 1
	}

	signal.Stop(stop)

	shutdownCtx, shutdownCancel := context.WithTimeout(
		context.Background(),
		cfg.ShutdownTimeout,
	)

	httpShutdownDone := make(chan error, 1)
	grpcShutdownDone := make(chan error, 1)

	go func() {
		httpShutdownDone <- shutdownHTTP(shutdownCtx, httpServer)
	}()

	go func() {
		grpcShutdownDone <- shutdownGRPC(shutdownCtx, app.GRPCServer)
	}()

	if err := <-httpShutdownDone; err != nil {
		logger.Error("HTTP graceful shutdown failed; server closed", "error", err)
		exitCode = 1
	}

	if err := <-grpcShutdownDone; err != nil {
		logger.Error("gRPC graceful shutdown failed; server stopped", "error", err)
		exitCode = 1
	}

	if err := app.Close(shutdownCtx); err != nil {
		logger.Error("close application", "error", err)
	}

	shutdownCancel()
	appCancel()
	logger.Info("server stopped")

	if exitCode != 0 {
		os.Exit(exitCode)
	}
}

// shutdownHTTP ожидает завершения запросов и закрывает сервер при ошибке
func shutdownHTTP(ctx context.Context, srv *http.Server) error {
	err := srv.Shutdown(ctx)
	if err == nil {
		return nil
	}

	if closeErr := srv.Close(); closeErr != nil {
		return errors.Join(
			fmt.Errorf("graceful shutdown: %w", err),
			fmt.Errorf("force close server: %w", closeErr),
		)
	}

	return fmt.Errorf("graceful shutdown: %w", err)
}

// shutdownGRPC ожидает завершения запросов в пределах общего срока остановки
func shutdownGRPC(ctx context.Context, srv *grpc.Server) error {
	done := make(chan struct{})

	go func() {
		srv.GracefulStop()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		srv.Stop()
		<-done

		return fmt.Errorf("graceful shutdown: %w", ctx.Err())
	}
}
