package calendar

import (
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"net/url"
	"strings"

	"bnn/internal/pkg/calendar/gen"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

const (
	maxPushEndpointLength = 2048
	pushPublicKeySize     = 65
	pushAuthSize          = 16
)

func (s *Service) PushConfig(context.Context, *emptypb.Empty) (*gen.PushConfigResponse, error) {
	if !s.PushEnabled() {
		return &gen.PushConfigResponse{}, nil
	}
	return &gen.PushConfigResponse{Enabled: true, PublicKey: s.push.PublicKey()}, nil
}

func (s *Service) Subscribe(ctx context.Context, req *gen.SubscribeRequest) (*emptypb.Empty, error) {
	if !s.PushEnabled() {
		return nil, status.Error(codes.FailedPrecondition, codePushDisabled)
	}

	userID, err := parseUserID(req.GetUserId())
	if err != nil {
		return nil, err
	}
	endpoint := req.GetEndpoint()
	publicKey := req.GetClientPublicKey()
	auth := req.GetAuthSecret()

	if !validPushEndpoint(endpoint) {
		return nil, status.Error(codes.InvalidArgument, codeInvalidPushEndpoint)
	}
	if !validPushKeys(publicKey, auth) {
		return nil, status.Error(codes.InvalidArgument, codeInvalidPushKeys)
	}

	saved, err := s.repo.SaveSubscription(ctx, userID, endpoint, publicKey, auth)
	if err != nil {
		return nil, calendarError(ctx, err)
	}
	if !saved {
		return nil, status.Error(codes.AlreadyExists, codePushSubscriptionConflict)
	}
	return &emptypb.Empty{}, nil
}

func (s *Service) Unsubscribe(ctx context.Context, req *gen.UnsubscribeRequest) (*emptypb.Empty, error) {
	userID, err := parseUserID(req.GetUserId())
	if err != nil {
		return nil, err
	}
	endpoint := req.GetEndpoint()
	if endpoint == "" || len(endpoint) > maxPushEndpointLength {
		return nil, status.Error(codes.InvalidArgument, codeInvalidPushEndpoint)
	}
	if err := s.repo.DeleteSubscription(ctx, userID, endpoint); err != nil {
		return nil, calendarError(ctx, err)
	}
	return &emptypb.Empty{}, nil
}

func validPushEndpoint(endpoint string) bool {
	if endpoint == "" || len(endpoint) > maxPushEndpointLength {
		return false
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return false
	}
	if parsed.Scheme != "https" || parsed.User != nil || parsed.Host != parsed.Hostname() ||
		parsed.Path == "" || parsed.Path == "/" || strings.Contains(endpoint, "#") {
		return false
	}

	host := strings.ToLower(parsed.Hostname())
	switch host {
	case "fcm.googleapis.com", "updates.push.services.mozilla.com":
		return true
	default:
		return strings.HasSuffix(host, ".push.apple.com") ||
			strings.HasSuffix(host, ".notify.windows.com")
	}
}

func validPushKeys(publicKey, auth string) bool {
	encoding := base64.RawURLEncoding.Strict()
	if len(publicKey) != encoding.EncodedLen(pushPublicKeySize) || len(auth) != encoding.EncodedLen(pushAuthSize) {
		return false
	}
	publicBytes, err := encoding.DecodeString(publicKey)
	if err != nil {
		return false
	}
	if _, err := ecdh.P256().NewPublicKey(publicBytes); err != nil {
		return false
	}
	authBytes, err := encoding.DecodeString(auth)
	return err == nil && len(authBytes) == pushAuthSize
}
