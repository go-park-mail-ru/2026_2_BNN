package grpcutil

import (
	"context"
	"testing"

	"bnn/internal/pkg/metrics"
	"bnn/internal/pkg/utils/ctxutil"

	"github.com/prometheus/client_golang/prometheus"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

type contextStream struct {
	testStream
	ctx context.Context
}

func (s contextStream) Context() context.Context {
	return s.ctx
}

func TestOutgoingRequestID(t *testing.T) {
	id := uuid.NewV4().String()

	md, ok := metadata.FromOutgoingContext(outgoingRequestID(ctxutil.WithRequestID(context.Background(), id)))
	require.True(t, ok)
	assert.Equal(t, []string{id}, md.Get(requestIDKey))

	_, ok = metadata.FromOutgoingContext(outgoingRequestID(context.Background()))
	assert.False(t, ok)
}

func TestIncomingRequestID(t *testing.T) {
	id := uuid.NewV4().String()

	tests := []struct {
		name string
		md   metadata.MD
		keep bool
	}{
		{name: "valid id", md: metadata.Pairs(requestIDKey, id), keep: true},
		{name: "no id", md: metadata.MD{}},
		{name: "not uuid", md: metadata.Pairs(requestIDKey, "evil\nline")},
		{name: "two ids", md: metadata.Pairs(requestIDKey, id, requestIDKey, id)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := incomingRequestID(metadata.NewIncomingContext(context.Background(), tt.md))
			got, ok := ctxutil.GetRequestID(ctx)
			require.True(t, ok)
			_, err := uuid.FromString(got)
			require.NoError(t, err)
			assert.Equal(t, tt.keep, got == id)
		})
	}
}

func TestRequestIDInterceptors(t *testing.T) {
	id := uuid.NewV4().String()
	ctx := ctxutil.WithRequestID(context.Background(), id)
	incoming := metadata.NewIncomingContext(context.Background(), metadata.Pairs(requestIDKey, id))

	err := requestIDClientInterceptor(ctx, "/test/Unary", nil, nil, nil,
		func(ctx context.Context, _ string, _, _ any, _ *grpc.ClientConn, _ ...grpc.CallOption) error {
			md, _ := metadata.FromOutgoingContext(ctx)
			assert.Equal(t, []string{id}, md.Get(requestIDKey))
			return nil
		})
	require.NoError(t, err)

	_, err = requestIDStreamClientInterceptor(ctx, nil, nil, "/test/Stream",
		func(ctx context.Context, _ *grpc.StreamDesc, _ *grpc.ClientConn, _ string, _ ...grpc.CallOption) (grpc.ClientStream, error) {
			md, _ := metadata.FromOutgoingContext(ctx)
			assert.Equal(t, []string{id}, md.Get(requestIDKey))
			return nil, nil
		})
	require.NoError(t, err)

	_, err = requestIDInterceptor(incoming, nil, &grpc.UnaryServerInfo{}, func(ctx context.Context, _ any) (any, error) {
		got, _ := ctxutil.GetRequestID(ctx)
		assert.Equal(t, id, got)
		return nil, nil
	})
	require.NoError(t, err)

	interceptor := streamInterceptor(metrics.NewGRPC(prometheus.NewRegistry()))
	err = interceptor(nil, contextStream{ctx: incoming}, &grpc.StreamServerInfo{FullMethod: "/test/Stream"},
		func(_ any, stream grpc.ServerStream) error {
			got, _ := ctxutil.GetRequestID(stream.Context())
			assert.Equal(t, id, got)
			return nil
		})
	require.NoError(t, err)
}
