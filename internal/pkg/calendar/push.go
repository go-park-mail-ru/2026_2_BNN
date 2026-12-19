package calendar

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/calendar/repo/postgres"

	webpush "github.com/SherClockHolmes/webpush-go"
)

const pushRequestTimeout = 8 * time.Second

type PushSender struct {
	options webpush.Options
}

type pushResponse struct {
	statusCode int
	retryAfter string
}

type pushPayload struct {
	Type           string `json:"type"`
	UserID         string `json:"user_id"`
	NoteID         string `json:"note_id"`
	NotificationID string `json:"notification_id"`
}

func NewPushSender(
	publicKey string,
	privateKey string,
	contact string,
) (*PushSender, error) {
	publicKey = strings.TrimSpace(publicKey)
	privateKey = strings.TrimSpace(privateKey)
	contact = strings.TrimSpace(contact)

	if publicKey == "" && privateKey == "" && contact == "" {
		return nil, nil
	}

	if publicKey == "" || privateKey == "" || contact == "" {
		return nil, errors.New(
			"incomplete calendar VAPID configuration",
		)
	}

	if err := validateVAPIDKeys(publicKey, privateKey); err != nil {
		return nil, err
	}

	contact = strings.TrimPrefix(contact, "mailto:")

	address, err := mail.ParseAddress(contact)
	if err != nil || address.Address != contact || address.Name != "" {
		return nil, errors.New(
			"invalid calendar VAPID contact",
		)
	}

	client := &http.Client{
		Timeout: pushRequestTimeout,
		CheckRedirect: func(
			_ *http.Request,
			_ []*http.Request,
		) error {
			return http.ErrUseLastResponse
		},
	}

	return &PushSender{
		options: webpush.Options{
			HTTPClient:      client,
			Subscriber:      contact,
			VAPIDPublicKey:  publicKey,
			VAPIDPrivateKey: privateKey,
		},
	}, nil
}

func validateVAPIDKeys(
	publicKey string,
	privateKey string,
) error {
	publicBytes, err := base64.RawURLEncoding.Strict().
		DecodeString(publicKey)
	if err != nil {
		return errors.New(
			"invalid calendar VAPID public key encoding",
		)
	}

	privateBytes, err := base64.RawURLEncoding.Strict().
		DecodeString(privateKey)
	if err != nil {
		return errors.New(
			"invalid calendar VAPID private key encoding",
		)
	}

	curve := ecdh.P256()

	public, err := curve.NewPublicKey(publicBytes)
	if err != nil {
		return errors.New(
			"invalid calendar VAPID public key",
		)
	}

	private, err := curve.NewPrivateKey(privateBytes)
	if err != nil {
		return errors.New(
			"invalid calendar VAPID private key",
		)
	}

	if !bytes.Equal(
		private.PublicKey().Bytes(),
		public.Bytes(),
	) {
		return errors.New(
			"calendar VAPID keys do not match",
		)
	}

	return nil
}

func (p *PushSender) PublicKey() string {
	if p == nil {
		return ""
	}

	return p.options.VAPIDPublicKey
}

func (p *PushSender) send(ctx context.Context, job postgres.PushJob, remaining time.Duration) (pushResponse, error) {
	payload, err := json.Marshal(pushPayload{
		Type:           models.NotificationTypeReminder,
		UserID:         job.UserID,
		NoteID:         job.NoteID,
		NotificationID: job.NotificationID,
	})
	if err != nil {
		return pushResponse{}, err
	}

	subscription := webpush.Subscription{
		Endpoint: job.Endpoint,
		Keys:     webpush.Keys{P256dh: job.PublicKey, Auth: job.Auth},
	}
	options := p.options
	options.TTL = int(remaining / time.Second)
	options.Topic = strings.ReplaceAll(job.NotificationID, "-", "")

	response, err := webpush.SendNotificationWithContext(ctx, payload, &subscription, &options)
	if err != nil {
		return pushResponse{}, err
	}
	defer response.Body.Close()
	return pushResponse{
		statusCode: response.StatusCode,
		retryAfter: response.Header.Get("Retry-After"),
	}, nil
}
