package noteshare

import (
	"bnn/internal/models"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"net/http"
	"time"

	"bnn/internal/pkg/attachments"
	attachmentgen "bnn/internal/pkg/attachments/delivery/grpc/gen"
	notespg "bnn/internal/pkg/notes/repo/postgres"
	"bnn/internal/pkg/noteshare/gen"
	"bnn/internal/pkg/utils/grpcconv"
	"bnn/internal/pkg/utils/grpcerr"

	uuid "github.com/satori/go.uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

const (
	tokenBytes    = 32
	maxSharedFile = 10 << 20
	maxSharedNote = 16 << 20
)

type shareRepo interface {
	ReadShareExpiry(
		ctx context.Context,
		userID, noteID uuid.UUID,
	) (*time.Time, error)

	RotateShare(
		ctx context.Context,
		userID, noteID uuid.UUID,
		tokenHash []byte,
		ttl time.Duration,
	) (time.Time, error)

	RevokeShare(
		ctx context.Context,
		userID, noteID uuid.UUID,
	) error

	ReadSharedNote(
		ctx context.Context,
		tokenHash []byte,
	) ([]byte, error)

	ReadSharedAttachmentPath(
		ctx context.Context,
		tokenHash []byte,
		attachmentID uuid.UUID,
	) (string, error)

	ReadSharedNoteSnapshot(
		ctx context.Context,
		tokenHash []byte,
	) (notespg.SharedNoteSnapshot, error)

	CreateSharedNoteCopy(
		ctx context.Context,
		tokenHash []byte,
		source notespg.SharedNoteSnapshot,
		note models.Note,
	) error
}

type Server struct {
	gen.UnimplementedNoteSharesServer

	repo    shareRepo
	files   attachments.FileRepo
	headers copyImageStorage
	icons   copyImageStorage
	ttl     time.Duration
}

func NewServer(
	repo shareRepo,
	files attachments.FileRepo,
	headers copyImageStorage,
	icons copyImageStorage,
	ttl time.Duration,
) *Server {
	return &Server{
		repo:    repo,
		files:   files,
		headers: headers,
		icons:   icons,
		ttl:     ttl,
	}
}

func ownerIDs(in *gen.ShareOwnerRequest) (uuid.UUID, uuid.UUID, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	noteID, err := grpcconv.ParseUUID(in.GetNoteId())
	return userID, noteID, err
}

func (s *Server) GetShare(
	ctx context.Context,
	in *gen.ShareOwnerRequest,
) (*gen.ShareLink, error) {
	userID, noteID, err := ownerIDs(in)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	expires, err := s.repo.ReadShareExpiry(ctx, userID, noteID)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	return &gen.ShareLink{ExpiresAt: grpcconv.OptionalTimeToProto(expires)}, nil
}

func (s *Server) RotateShare(
	ctx context.Context,
	in *gen.ShareOwnerRequest,
) (*gen.ShareLink, error) {
	userID, noteID, err := ownerIDs(in)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	hash := sha256.Sum256(raw)

	expires, err := s.repo.RotateShare(ctx, userID, noteID, hash[:], s.ttl)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	return &gen.ShareLink{
		Token:     base64.RawURLEncoding.EncodeToString(raw),
		ExpiresAt: grpcconv.TimeToProto(expires),
	}, nil
}

func (s *Server) RevokeShare(
	ctx context.Context,
	in *gen.ShareOwnerRequest,
) (*emptypb.Empty, error) {
	userID, noteID, err := ownerIDs(in)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	if err := s.repo.RevokeShare(ctx, userID, noteID); err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	return &emptypb.Empty{}, nil
}

func shareTokenHash(token string) ([]byte, error) {
	if len(token) != base64.RawURLEncoding.EncodedLen(tokenBytes) {
		return nil, status.Error(codes.NotFound, "share not available")
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(raw) != tokenBytes {
		return nil, status.Error(codes.NotFound, "share not available")
	}
	hash := sha256.Sum256(raw)
	return hash[:], nil
}

func (s *Server) GetSharedNote(
	ctx context.Context,
	in *gen.SharedNoteRequest,
) (*gen.SharedNote, error) {
	hash, err := shareTokenHash(in.GetToken())
	if err != nil {
		return nil, err
	}
	body, err := s.repo.ReadSharedNote(ctx, hash)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	if len(body) > maxSharedNote {
		return nil, status.Error(codes.ResourceExhausted, "shared note is too large")
	}
	return &gen.SharedNote{Json: body}, nil
}

func (s *Server) GetSharedAttachment(
	ctx context.Context,
	in *gen.SharedAttachmentRequest,
) (*attachmentgen.File, error) {
	hash, err := shareTokenHash(in.GetToken())
	if err != nil {
		return nil, err
	}
	id, err := grpcconv.ParseUUID(in.GetAttachmentId())
	if err != nil {
		return nil, status.Error(codes.NotFound, "attachment not available")
	}
	path, err := s.repo.ReadSharedAttachmentPath(ctx, hash, id)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	file, err := s.files.GetFile(ctx, path)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	defer file.Body.Close()

	data, err := io.ReadAll(io.LimitReader(file.Body, maxSharedFile+1))
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	if len(data) > maxSharedFile {
		return nil, status.Error(codes.ResourceExhausted, "attachment is too large")
	}

	contentType := http.DetectContentType(data)
	switch contentType {
	case "image/jpeg", "image/png", "image/webp", "image/gif", "application/pdf":
		return &attachmentgen.File{
			Data: data, ContentType: contentType, Size: int64(len(data)),
		}, nil
	default:
		return nil, status.Error(codes.NotFound, "attachment not available")
	}
}
