package push

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pushv1 "github.com/sonncat/template/internal/generated/push/v1"
)

//go:generate go tool mockgen -source=grpc_client.go -destination=grpc_mocks_test.go -package=push

type pushSender interface {
	SendPush(
		ctx context.Context,
		request *pushv1.SendPushRequest,
		opts ...grpc.CallOption,
	) (*pushv1.SendPushResponse, error)
}

type metadataCarrier metadata.MD

func (c metadataCarrier) Get(key string) string {
	values := metadata.MD(c).Get(key)
	if len(values) == 0 {
		return ""
	}

	return values[0]
}

func (c metadataCarrier) Set(key, value string) {
	metadata.MD(c).Set(key, value)
}

func (c metadataCarrier) Keys() []string {
	keys := make([]string, 0, len(c))
	for key := range c {
		keys = append(keys, key)
	}

	return keys
}

// GRPCClient отправляет запросы координат через Push Service
type GRPCClient struct {
	conn     *grpc.ClientConn
	client   pushSender
	timeout  time.Duration
	tracer   trace.Tracer
	duration metric.Float64Histogram
}

// NewGRPC создаёт одно соединение с Push Service
func NewGRPC(
	address string,
	timeout time.Duration,
	tracer trace.Tracer,
	meter metric.Meter,
) (*GRPCClient, error) {
	duration, err := meter.Float64Histogram(
		"rpc.client.duration",
		metric.WithDescription("Duration of outgoing gRPC calls"),
		metric.WithUnit("s"),
		metric.WithExplicitBucketBoundaries(
			0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5,
		),
	)
	if err != nil {
		return nil, fmt.Errorf("create gRPC client duration histogram: %w", err)
	}

	conn, err := grpc.NewClient(
		address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, fmt.Errorf("create push gRPC client: %w", err)
	}

	return &GRPCClient{
		conn:     conn,
		client:   pushv1.NewPushServiceClient(conn),
		timeout:  timeout,
		tracer:   tracer,
		duration: duration,
	}, nil
}

// Close закрывает соединение с Push Service
func (c *GRPCClient) Close() {
	if c.conn != nil {
		_ = c.conn.Close()
	}
}

// RequestPosition отправляет запрос координаты устройству водителя
func (c *GRPCClient) RequestPosition(
	ctx context.Context,
	tripID uuid.UUID,
	driverID uuid.UUID,
) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	ctx, span := c.tracer.Start(
		ctx,
		"push.grpc.send",
		trace.WithSpanKind(trace.SpanKindClient),
	)
	defer span.End()

	md, _ := metadata.FromOutgoingContext(ctx)
	md = md.Copy()
	propagation.TraceContext{}.Inject(ctx, metadataCarrier(md))
	ctx = metadata.NewOutgoingContext(ctx, md)

	request := &pushv1.SendPushRequest{
		RequestId:   uuid.NewString(),
		RecipientId: driverID.String(),
		Kind:        pushv1.PushKind_PUSH_KIND_REQUEST_POSITION,
		Data: map[string]string{
			"trip_id": tripID.String(),
		},
	}

	started := time.Now()

	_, err := c.client.SendPush(ctx, request)

	code := status.Code(err)
	method := pushv1.PushService_SendPush_FullMethodName
	if index := strings.LastIndex(method, "/"); index >= 0 {
		method = method[index+1:]
	}

	c.duration.Record(
		ctx,
		time.Since(started).Seconds(),
		metric.WithAttributes(
			attribute.String("rpc.method", method),
			attribute.Int("rpc.grpc.status_code", int(code)),
		),
	)

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, code.String())

		return fmt.Errorf("send push request: %w", err)
	}

	return nil
}
