package push

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pushv1 "github.com/verdex4/go-course-avito/internal/generated/push/v1"
)

const grpcTracerName = "trip-service/gateway/push/grpc"

type GRPCGateway struct {
	client  pushv1.PushServiceClient
	timeout time.Duration
	logger  *slog.Logger
}

func NewGRPC(client pushv1.PushServiceClient, timeout time.Duration, logger *slog.Logger) *GRPCGateway {
	return &GRPCGateway{
		client:  client,
		timeout: timeout,
		logger:  logger,
	}
}

func (g *GRPCGateway) RequestPosition(ctx context.Context, driverID, tripID uuid.UUID) error {
	tracer := otel.Tracer(grpcTracerName)
	ctx, span := tracer.Start(ctx, "push.RequestPosition",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("push.trip_id", tripID.String()),
			attribute.String("push.driver_id", driverID.String()),
		),
	)
	defer span.End()

	callCtx, cancel := context.WithTimeout(ctx, g.timeout)
	defer cancel()

	_, err := g.client.SendPush(callCtx, &pushv1.SendPushRequest{
		RequestId:   uuid.New().String(),
		RecipientId: driverID.String(),
		Kind:        pushv1.PushKind_PUSH_KIND_REQUEST_POSITION,
		Data: map[string]string{
			"trip_id": tripID.String(),
		},
	})
	if err != nil {
		return g.handleError(ctx, err)
	}

	return nil
}

func (g *GRPCGateway) handleError(ctx context.Context, err error) error {
	code := status.Code(err)

	switch code {
	case codes.Unavailable:
		g.logger.WarnContext(ctx, "push service unavailable", "error", err)
	case codes.DeadlineExceeded:
		g.logger.WarnContext(ctx, "push service deadline exceeded", "error", err)
	case codes.ResourceExhausted:
		g.logger.WarnContext(ctx, "push service resource exhausted", "error", err)
	default:
		g.logger.ErrorContext(ctx, "push service error", "grpc_code", code.String(), "error", err)
	}

	return fmt.Errorf("push service grpc error (code=%s): %w", code, err)
}
