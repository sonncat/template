package main

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthv1 "google.golang.org/grpc/health/grpc_health_v1"
)

func startGRPCWithActiveStream(
	t *testing.T,
) (*grpc.Server, context.CancelFunc) {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	server := grpc.NewServer()
	healthServer := health.NewServer()
	healthServer.SetServingStatus("", healthv1.HealthCheckResponse_SERVING)
	healthv1.RegisterHealthServer(server, healthServer)

	serveDone := make(chan struct{})

	go func() {
		defer close(serveDone)

		if serveErr := server.Serve(listener); serveErr != nil &&
			!errors.Is(serveErr, grpc.ErrServerStopped) {
			t.Errorf("serve: %v", serveErr)
		}
	}()

	t.Cleanup(func() {
		server.Stop()

		select {
		case <-serveDone:
		case <-time.After(5 * time.Second):
			t.Error("gRPC server did not stop")
		}
	})

	connection, err := grpc.NewClient(
		"passthrough:///"+listener.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("create gRPC client: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := connection.Close(); closeErr != nil {
			t.Errorf("close client: %v", closeErr)
		}
	})

	streamCtx, streamCancel := context.WithCancel(context.Background())
	t.Cleanup(streamCancel)

	stream, err := healthv1.NewHealthClient(connection).Watch(
		streamCtx,
		&healthv1.HealthCheckRequest{},
	)
	if err != nil {
		t.Fatalf("open health stream: %v", err)
	}

	if _, err := stream.Recv(); err != nil {
		t.Fatalf("receive initial health status: %v", err)
	}

	return server, streamCancel
}

func TestShutdownGRPCWaitsForActiveStream(t *testing.T) {
	server, cancelStream := startGRPCWithActiveStream(t)

	shutdownCtx, shutdownCancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer shutdownCancel()

	shutdownDone := make(chan error, 1)

	go func() {
		shutdownDone <- shutdownGRPC(shutdownCtx, server)
	}()

	// Сервер не должен завершиться, пока поток остаётся открытым
	select {
	case err := <-shutdownDone:
		t.Fatalf("shutdown returned before stream ended: %v", err)
	default:
	}

	cancelStream()

	select {
	case err := <-shutdownDone:
		if err != nil {
			t.Errorf("shutdown error = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown did not finish after stream cancellation")
	}
}

func TestShutdownGRPCStopsServerWhenContextCanceled(t *testing.T) {
	server, _ := startGRPCWithActiveStream(t)

	shutdownCtx, shutdownCancel := context.WithCancel(context.Background())
	shutdownCancel()

	err := shutdownGRPC(shutdownCtx, server)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("shutdown error = %v, want context canceled", err)
	}
}
