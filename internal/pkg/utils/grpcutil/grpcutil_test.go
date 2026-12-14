package grpcutil

import (
	"context"
	"testing"

	"bnn/internal/pkg/metrics"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestNewServer(t *testing.T) {
	server := NewServer(metrics.NewGRPC(prometheus.NewRegistry()))
	t.Cleanup(server.Stop)
	assert.NotNil(t, server)
}

func TestNewClient(t *testing.T) {
	conn, err := NewClient("localhost:9001")
	require.NoError(t, err)
	assert.NoError(t, conn.Close())
}

func TestServeListenError(t *testing.T) {
	server := NewServer(metrics.NewGRPC(prometheus.NewRegistry()))
	t.Cleanup(server.Stop)
	err := Serve(server, "bad address")
	assert.Error(t, err)
}

func TestRecoveryInterceptor(t *testing.T) {
	info := &grpc.UnaryServerInfo{FullMethod: "/test/Method"}

	resp, err := recoveryInterceptor(context.Background(), nil, info, func(ctx context.Context, req any) (any, error) {
		return "ok", nil
	})
	require.NoError(t, err)
	assert.Equal(t, "ok", resp)

	_, err = recoveryInterceptor(context.Background(), nil, info, func(ctx context.Context, req any) (any, error) {
		panic("boom")
	})
	assert.Equal(t, codes.Internal, status.Code(err))
}

type testStream struct {
	grpc.ServerStream
}

func (testStream) Context() context.Context { return context.Background() }

func TestStreamInterceptor(t *testing.T) {
	interceptor := streamInterceptor(metrics.NewGRPC(prometheus.NewRegistry()))
	info := &grpc.StreamServerInfo{FullMethod: "/test/Stream"}

	err := interceptor(nil, testStream{}, info, func(any, grpc.ServerStream) error { return nil })
	require.NoError(t, err)

	err = interceptor(nil, testStream{}, info, func(any, grpc.ServerStream) error {
		return status.Error(codes.NotFound, "nope")
	})
	assert.Equal(t, codes.NotFound, status.Code(err))

	err = interceptor(nil, testStream{}, info, func(any, grpc.ServerStream) error { panic("boom") })
	assert.Equal(t, codes.Internal, status.Code(err))
}
