package grpcutil

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	"bnn/internal/pkg/metrics"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

const maxMessageSize = 20 << 20

func NewServer(
	grpcMetrics metrics.GRPC,
	extraOptions ...grpc.ServerOption,
) *grpc.Server {
	options := []grpc.ServerOption{
		grpc.MaxRecvMsgSize(maxMessageSize),
		grpc.MaxSendMsgSize(maxMessageSize),
		grpc.ChainUnaryInterceptor(
			loggingInterceptor,
			metricsInterceptor(grpcMetrics),
			recoveryInterceptor,
		),
		grpc.ChainStreamInterceptor(streamInterceptor(grpcMetrics)),
	}

	options = append(options, extraOptions...)

	return grpc.NewServer(options...)
}

func NewClient(addr string) (*grpc.ClientConn, error) {
	return grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(maxMessageSize),
			grpc.MaxCallSendMsgSize(maxMessageSize),
		),
	)
}

func Serve(server *grpc.Server, addr string) error {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("Starting gRPC server", "address", addr)
		errCh <- server.Serve(listener)
	}()

	signalCh := make(chan os.Signal, 1)
	signal.Notify(signalCh, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(signalCh)

	select {
	case err := <-errCh:
		if err == nil || errors.Is(err, grpc.ErrServerStopped) {
			return nil
		}
		return fmt.Errorf("serve grpc: %w", err)
	case sig := <-signalCh:
		slog.Info("Received signal, shutting down", "signal", sig)
		stopped := make(chan struct{})
		go func() { server.GracefulStop(); close(stopped) }()
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		select {
		case <-stopped:
		case <-timer.C:
			server.Stop()
			<-stopped
		}
		return nil
	}
}

func recoveryInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			slog.ErrorContext(ctx, "Panic recovered", "method", info.FullMethod, "error", rec, "stack", string(debug.Stack()))
			err = status.Error(codes.Internal, "internal error")
		}
	}()

	return handler(ctx, req)
}

func loggingInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	start := time.Now()
	resp, err := handler(ctx, req)
	duration := time.Since(start)
	code := status.Code(err)

	if err != nil {
		slog.WarnContext(ctx, "gRPC request failed",
			"method", info.FullMethod,
			"code", code.String(),
			"duration", duration,
			"error", err,
		)
	} else {
		slog.InfoContext(ctx, "gRPC request handled",
			"method", info.FullMethod,
			"code", code.String(),
			"duration", duration,
		)
	}

	return resp, err
}

func metricsInterceptor(m metrics.GRPC) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()
		resp, err := handler(ctx, req)
		duration := time.Since(start)

		m.IncreaseHits(info.FullMethod)
		m.ObserveDuration(info.FullMethod, duration)
		if err != nil {
			m.IncreaseErr(info.FullMethod, status.Code(err).String())
		}

		return resp, err
	}
}

func streamInterceptor(m metrics.GRPC) grpc.StreamServerInterceptor {
	return func(srv any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) (err error) {
		ctx := stream.Context()
		start := time.Now()

		defer func() {
			if rec := recover(); rec != nil {
				slog.ErrorContext(ctx, "Panic recovered", "method", info.FullMethod, "error", rec, "stack", string(debug.Stack()))
				err = status.Error(codes.Internal, "internal error")
			}

			duration := time.Since(start)
			code := status.Code(err)
			m.IncreaseHits(info.FullMethod)
			m.ObserveDuration(info.FullMethod, duration)
			if err != nil {
				m.IncreaseErr(info.FullMethod, code.String())
				slog.WarnContext(ctx, "gRPC stream failed", "method", info.FullMethod, "code", code.String(), "duration", duration, "error", err)
				return
			}
			slog.InfoContext(ctx, "gRPC stream handled", "method", info.FullMethod, "code", code.String(), "duration", duration)
		}()

		return handler(srv, stream)
	}
}
