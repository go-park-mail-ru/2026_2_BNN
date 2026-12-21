package calendar

import (
	"net/http"

	"bnn/internal/pkg/calendar/gen"
	"bnn/internal/pkg/utils/ctxutil"

	"google.golang.org/protobuf/types/known/emptypb"
)

type PushConfigResponse struct {
	Enabled   bool   `json:"enabled"`
	PublicKey string `json:"public_key,omitempty"`
}

type PushSubscriptionKeys struct {
	P256dh string `json:"p256dh"`
	Auth   string `json:"auth"`
}

type PushSubscribeRequest struct {
	Endpoint       string               `json:"endpoint"`
	ExpirationTime *int64               `json:"expirationTime"`
	Keys           PushSubscriptionKeys `json:"keys"`
}

type PushUnsubscribeRequest struct {
	Endpoint string `json:"endpoint"`
}

func (h *HTTPHandler) PushConfig(
	w http.ResponseWriter,
	r *http.Request,
) {
	if _, ok := ctxutil.GetUserID(r.Context()); !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	result, err := h.client.PushConfig(
		r.Context(),
		&emptypb.Empty{},
	)
	if err != nil {
		writeCalendarError(w, r, err)
		return
	}

	response := PushConfigResponse{
		Enabled:   result.GetEnabled(),
		PublicKey: result.GetPublicKey(),
	}

	writeCalendarJSON(w, http.StatusOK, response)
}

func (h *HTTPHandler) Subscribe(
	w http.ResponseWriter,
	r *http.Request,
) {
	userID, ok := ctxutil.GetUserID(r.Context())
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	var request PushSubscribeRequest

	if !decodeCalendarBody(w, r, &request) {
		return
	}

	_, err := h.client.Subscribe(
		r.Context(),
		&gen.SubscribeRequest{
			UserId:          userID.String(),
			Endpoint:        request.Endpoint,
			ClientPublicKey: request.Keys.P256dh,
			AuthSecret:      request.Keys.Auth,
		},
	)
	if err != nil {
		writeCalendarError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *HTTPHandler) Unsubscribe(
	w http.ResponseWriter,
	r *http.Request,
) {
	userID, ok := ctxutil.GetUserID(r.Context())
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	var request PushUnsubscribeRequest

	if !decodeCalendarBody(w, r, &request) {
		return
	}

	_, err := h.client.Unsubscribe(
		r.Context(),
		&gen.UnsubscribeRequest{
			UserId:   userID.String(),
			Endpoint: request.Endpoint,
		},
	)
	if err != nil {
		writeCalendarError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
