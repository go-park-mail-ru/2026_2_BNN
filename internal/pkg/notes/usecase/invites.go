package usecase

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/url"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"

	uuid "github.com/satori/go.uuid"
)

type inviteConfig struct {
	key      []byte
	frontend *url.URL
	ttl      time.Duration
}

var errInvitesUnconfigured = errors.New("note invites are not configured")

func NewUsecaseWithInvites(repo notes.Repo, authClient AuthClient, secretHex, frontendURL string, ttl time.Duration) (*Usecase, error) {
	key, err := hex.DecodeString(secretHex)
	if err != nil || len(key) != 32 {
		return nil, errors.New("NOTE_INVITE_SECRET must contain 32 bytes encoded as 64 hex characters")
	}
	frontend, err := url.Parse(frontendURL)
	if err != nil || frontend.Host == "" || (frontend.Scheme != "https" && frontend.Scheme != "http") || frontend.User != nil || frontend.RawQuery != "" || frontend.Fragment != "" {
		return nil, errors.New("FRONTEND_URL must be an absolute HTTP(S) URL without credentials, query or fragment")
	}
	if ttl <= 0 {
		return nil, errors.New("NOTE_INVITE_TTL must be positive")
	}
	uc := NewUsecase(repo, authClient)
	uc.invites = &inviteConfig{key: key, frontend: frontend, ttl: ttl}
	return uc, nil
}

func (u *Usecase) inviteToken(id uuid.UUID) string {
	payload := make([]byte, 17, 49)
	payload[0] = 1
	copy(payload[1:], id[:])
	mac := hmac.New(sha256.New, u.invites.key)
	_, _ = mac.Write([]byte("BNN:note-invite:v1\x00"))
	_, _ = mac.Write(payload)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(payload))
}

func (u *Usecase) inviteID(token string) (uuid.UUID, error) {
	if len(token) != 66 {
		return uuid.Nil, models.ErrNoteInviteNotFound
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(raw) != 49 || raw[0] != 1 {
		return uuid.Nil, models.ErrNoteInviteNotFound
	}
	mac := hmac.New(sha256.New, u.invites.key)
	_, _ = mac.Write([]byte("BNN:note-invite:v1\x00"))
	_, _ = mac.Write(raw[:17])
	if !hmac.Equal(raw[17:], mac.Sum(nil)) {
		return uuid.Nil, models.ErrNoteInviteNotFound
	}
	var id uuid.UUID
	copy(id[:], raw[1:17])
	if id == uuid.Nil {
		return uuid.Nil, models.ErrNoteInviteNotFound
	}
	return id, nil
}

func (u *Usecase) inviteLink(invite models.NoteInvite) *models.NoteInviteLink {
	target := u.invites.frontend.JoinPath("invite", u.inviteToken(invite.ID))
	return &models.NoteInviteLink{URL: target.String(), Role: invite.Role, ExpiresAt: invite.ExpiresAt}
}

func (u *Usecase) GetInviteLink(ctx context.Context, userID, noteID uuid.UUID) (*models.NoteInviteLink, error) {
	if u.invites == nil {
		return nil, errInvitesUnconfigured
	}
	invite, err := u.repo.ReadInvite(ctx, userID, noteID)
	if err != nil || invite == nil {
		return nil, err
	}
	return u.inviteLink(*invite), nil
}

func (u *Usecase) RotateInviteLink(ctx context.Context, userID, noteID uuid.UUID) (*models.NoteInviteLink, error) {
	if u.invites == nil {
		return nil, errInvitesUnconfigured
	}
	invite, err := u.repo.RotateInvite(ctx, userID, noteID, uuid.NewV4(), u.invites.ttl)
	if err != nil {
		return nil, err
	}
	return u.inviteLink(invite), nil
}

func (u *Usecase) RevokeInviteLink(ctx context.Context, userID, noteID uuid.UUID) error {
	return u.repo.RevokeInvite(ctx, userID, noteID)
}

func (u *Usecase) AcceptNoteInvite(ctx context.Context, userID uuid.UUID, token string) (models.NoteInviteAcceptance, error) {
	if u.invites == nil {
		return models.NoteInviteAcceptance{}, errInvitesUnconfigured
	}
	id, err := u.inviteID(token)
	if err != nil {
		return models.NoteInviteAcceptance{}, err
	}
	return u.repo.AcceptInvite(ctx, userID, id)
}
