package grpcutil

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"

	"bnn/internal/pkg/metrics"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

func loadTLSConfig() (*tls.Config, error) {
	caFile := os.Getenv("GRPC_TLS_CA")
	certFile := os.Getenv("GRPC_TLS_CERT")
	keyFile := os.Getenv("GRPC_TLS_KEY")

	if caFile == "" || certFile == "" || keyFile == "" {
		return nil, fmt.Errorf(
			"GRPC_TLS_CA, GRPC_TLS_CERT and GRPC_TLS_KEY must be set",
		)
	}

	certificate, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, fmt.Errorf("load gRPC certificate and key: %w", err)
	}

	caPEM, err := os.ReadFile(caFile)
	if err != nil {
		return nil, fmt.Errorf("read gRPC CA certificate: %w", err)
	}

	caPool := x509.NewCertPool()
	if !caPool.AppendCertsFromPEM(caPEM) {
		return nil, fmt.Errorf("gRPC CA file contains no valid certificates")
	}

	return &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{certificate},
		RootCAs:      caPool,
	}, nil
}

func NewMTLSServer(grpcMetrics metrics.GRPC) (*grpc.Server, error) {
	config, err := loadTLSConfig()
	if err != nil {
		return nil, err
	}

	config.ClientCAs = config.RootCAs
	config.ClientAuth = tls.RequireAndVerifyClientCert

	return NewServer(
		grpcMetrics,
		grpc.Creds(credentials.NewTLS(config)),
	), nil
}

func NewMTLSClient(
	addr string,
	serverName string,
) (*grpc.ClientConn, error) {
	if serverName == "" {
		return nil, fmt.Errorf("gRPC TLS server name must be set")
	}

	config, err := loadTLSConfig()
	if err != nil {
		return nil, err
	}

	config.ServerName = serverName

	return grpc.NewClient(
		addr,
		grpc.WithTransportCredentials(credentials.NewTLS(config)),
		grpc.WithChainUnaryInterceptor(requestIDClientInterceptor),
		grpc.WithChainStreamInterceptor(requestIDStreamClientInterceptor),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(maxMessageSize),
			grpc.MaxCallSendMsgSize(maxMessageSize),
		),
	)
}
