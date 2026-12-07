package push

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/metric/noop"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pushv1 "github.com/sonncat/template/internal/generated/push/v1"
)

func testGRPCClient(t *testing.T, sender pushSender) *GRPCClient {
	t.Helper()

	meter := noop.NewMeterProvider().Meter("test")
	duration, err := meter.Float64Histogram("rpc.client.duration")
	if err != nil {
		t.Fatalf("create histogram: %v", err)
	}

	return &GRPCClient{
		client:   sender,
		timeout:  time.Second,
		tracer:   tracenoop.NewTracerProvider().Tracer("test"),
		duration: duration,
	}
}

func TestGRPCRequestPosition(t *testing.T) {
	ctrl := gomock.NewController(t)
	sender := NewMockpushSender(ctrl)

	tripID := uuid.New()
	driverID := uuid.New()

	sender.EXPECT().
		SendPush(gomock.Any(), gomock.Any()).
		DoAndReturn(func(
			ctx context.Context,
			request *pushv1.SendPushRequest,
			_ ...grpc.CallOption,
		) (*pushv1.SendPushResponse, error) {
			if _, ok := ctx.Deadline(); !ok {
				t.Error("push request has no deadline")
			}

			if _, err := uuid.Parse(request.RequestId); err != nil {
				t.Errorf("request_id = %q, want UUID", request.RequestId)
			}

			if request.RecipientId != driverID.String() {
				t.Errorf("recipient_id = %q, want %s", request.RecipientId, driverID)
			}

			if request.Kind != pushv1.PushKind_PUSH_KIND_REQUEST_POSITION {
				t.Errorf("kind = %v, want REQUEST_POSITION", request.Kind)
			}

			if request.Data["trip_id"] != tripID.String() {
				t.Errorf("trip_id = %q, want %s", request.Data["trip_id"], tripID)
			}

			return &pushv1.SendPushResponse{}, nil
		})

	err := testGRPCClient(t, sender).RequestPosition(
		context.Background(),
		tripID,
		driverID,
	)
	if err != nil {
		t.Fatalf("RequestPosition() error = %v", err)
	}
}

func TestGRPCRequestPositionPreservesStatus(t *testing.T) {
	tests := []codes.Code{
		codes.Unavailable,
		codes.DeadlineExceeded,
		codes.ResourceExhausted,
	}

	for _, want := range tests {
		t.Run(want.String(), func(t *testing.T) {
			ctrl := gomock.NewController(t)
			sender := NewMockpushSender(ctrl)

			sender.EXPECT().
				SendPush(gomock.Any(), gomock.Any()).
				Return(nil, status.Error(want, "push unavailable"))

			err := testGRPCClient(t, sender).RequestPosition(
				context.Background(),
				uuid.New(),
				uuid.New(),
			)

			if got := status.Code(err); got != want {
				t.Errorf("status = %v, want %v", got, want)
			}
		})
	}
}
