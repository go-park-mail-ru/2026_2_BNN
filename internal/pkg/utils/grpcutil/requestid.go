package grpcutil

import (
	"context"

	"bnn/internal/pkg/utils/ctxutil"

	uuid "github.com/satori/go.uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

const requestIDKey = "x-request-id"

type requestIDStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s requestIDStream) Context() context.Context {
	return s.ctx
}

func outgoingRequestID(ctx context.Context) context.Context {
	id, ok := ctxutil.GetRequestID(ctx)
	if !ok {
		return ctx
	}
	return metadata.AppendToOutgoingContext(ctx, requestIDKey, id)
}

func incomingRequestID(ctx context.Context) context.Context {
	md, _ := metadata.FromIncomingContext(ctx)
	ids := md.Get(requestIDKey)
	if len(ids) == 1 {
		if id, err := uuid.FromString(ids[0]); err == nil {
			return ctxutil.WithRequestID(ctx, id.String())
		}
	}
	return ctxutil.WithRequestID(ctx, uuid.NewV4().String())
}

func requestIDClientInterceptor(
	ctx context.Context,
	method string,
	req, reply any,
	cc *grpc.ClientConn,
	invoker grpc.UnaryInvoker,
	opts ...grpc.CallOption,
) error {
	return invoker(outgoingRequestID(ctx), method, req, reply, cc, opts...)
}

func requestIDStreamClientInterceptor(
	ctx context.Context,
	desc *grpc.StreamDesc,
	cc *grpc.ClientConn,
	method string,
	streamer grpc.Streamer,
	opts ...grpc.CallOption,
) (grpc.ClientStream, error) {
	return streamer(outgoingRequestID(ctx), desc, cc, method, opts...)
}

func requestIDInterceptor(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	return handler(incomingRequestID(ctx), req)
}
