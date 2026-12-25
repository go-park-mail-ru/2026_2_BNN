package noteshare

import (
	"context"
	"errors"
	"log/slog"
	"time"

	notespg "bnn/internal/pkg/notes/repo/postgres"
	"bnn/internal/pkg/noteshare/gen"
	"bnn/internal/pkg/utils/grpcconv"
	"bnn/internal/pkg/utils/grpcerr"

	uuid "github.com/satori/go.uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	maxSharedCopyFileBytes = 50 << 20
	copyCleanupTimeout     = 10 * time.Second
)

var sharedCopyFileExtensions = map[string]string{
	"image/jpeg":      ".jpg",
	"image/png":       ".png",
	"image/webp":      ".webp",
	"image/gif":       ".gif",
	"application/pdf": ".pdf",
}

func (s *Server) CopySharedNote(
	ctx context.Context,
	in *gen.CopySharedNoteRequest,
) (*gen.CopySharedNoteResponse, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil || userID == uuid.Nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"invalid user id",
		)
	}

	hash, err := shareTokenHash(in.GetToken())
	if err != nil {
		return nil, err
	}

	snapshot, err := s.repo.ReadSharedNoteSnapshot(ctx, hash)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	note, attachments, err := prepareSharedNoteCopy(
		snapshot.Body,
		userID,
	)
	if err != nil {
		return nil, err
	}

	uploaded := make(sharedCopyUploads, 0, len(attachments)+2)
	keepFiles := false

	defer func() {
		if !keepFiles {
			s.cleanupSharedCopyFiles(ctx, uploaded)
		}
	}()

	totalFileBytes := 0

	if note.Header != "" {
		var size int

		note.Header, size, err = copySharedNoteImage(
			ctx,
			s.headers,
			note.Header,
			&uploaded,
		)
		if err != nil {
			return nil, err
		}

		totalFileBytes += size
	}

	if note.IconImage != "" {
		var size int

		note.IconImage, size, err = copySharedNoteImage(
			ctx,
			s.icons,
			note.IconImage,
			&uploaded,
		)
		if err != nil {
			return nil, err
		}

		totalFileBytes += size
	}

	for _, attachment := range attachments {
		if err := ctx.Err(); err != nil {
			return nil, status.FromContextError(err).Err()
		}

		file, err := s.GetSharedAttachment(
			ctx,
			&gen.SharedAttachmentRequest{
				Token:        in.GetToken(),
				AttachmentId: attachment.sourceID.String(),
			},
		)
		if err != nil {
			return nil, err
		}

		fileSize := len(file.GetData())
		totalFileBytes += fileSize
		if totalFileBytes > maxSharedCopyFileBytes {
			return nil, status.Error(
				codes.ResourceExhausted,
				"copied attachments are too large",
			)
		}

		extension, ok := sharedCopyFileExtensions[file.GetContentType()]
		if !ok {
			return nil, status.Error(
				codes.NotFound,
				"attachment not available",
			)
		}

		target := attachment.target
		target.Path = target.ID.String() + extension

		if err := setSharedCopyAttachmentSize(
			&note.Blocks[attachment.blockIndex],
			fileSize,
		); err != nil {
			return nil, grpcerr.ToStatus(err)
		}

		err = uploaded.put(
			ctx,
			s.files,
			target.Path,
			file.GetData(),
			file.GetContentType(),
		)
		if err != nil {
			return nil, grpcerr.ToStatus(err)
		}

		note.Attachments = append(note.Attachments, target)
	}

	if err := validateSharedCopyBlockSizes(note.Blocks); err != nil {
		return nil, err
	}

	err = s.repo.CreateSharedNoteCopy(
		ctx,
		hash,
		snapshot,
		note,
	)
	if err != nil {
		if errors.Is(err, notespg.ErrSharedCopyCommitUncertain) {
			keepFiles = true

			slog.WarnContext(
				ctx,
				"Shared note copy commit result is unknown",
				"note_id", note.ID.String(),
			)
		}

		return nil, grpcerr.ToStatus(err)
	}

	keepFiles = true

	return &gen.CopySharedNoteResponse{
		NoteId: note.ID.String(),
	}, nil
}

func (s *Server) cleanupSharedCopyFiles(
	ctx context.Context,
	uploads sharedCopyUploads,
) {
	if len(uploads) == 0 {
		return
	}

	cleanupCtx, cancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		copyCleanupTimeout,
	)
	defer cancel()

	for _, upload := range uploads {
		err := upload.storage.DeleteFile(
			cleanupCtx,
			upload.key,
		)
		if err != nil {
			slog.ErrorContext(
				cleanupCtx,
				"Failed to clean up copied file",
				"key", upload.key,
				"error", err,
			)
		}
	}
}
