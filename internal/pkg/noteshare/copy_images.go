package noteshare

import (
	"context"
	"io"
	"net/http"
	"path"
	"strings"

	"bnn/internal/pkg/attachments"
	"bnn/internal/pkg/utils/grpcerr"

	uuid "github.com/satori/go.uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const maxSharedCopyImageBytes = 5 << 20

type copyImageStorage interface {
	attachments.FileRepo
	PublicPath(key string) (string, error)
}

type sharedCopyUpload struct {
	storage attachments.FileRepo
	key     string
}

type sharedCopyUploads []sharedCopyUpload

func (u *sharedCopyUploads) put(
	ctx context.Context,
	storage attachments.FileRepo,
	key string,
	data []byte,
	contentType string,
) error {
	*u = append(*u, sharedCopyUpload{
		storage: storage,
		key:     key,
	})

	return storage.PutFile(ctx, key, data, contentType)
}

func copySharedNoteImage(
	ctx context.Context,
	storage copyImageStorage,
	sourcePath string,
	uploads *sharedCopyUploads,
) (string, int, error) {
	if storage == nil {
		return "", 0, status.Error(
			codes.Internal,
			"image storage is not configured",
		)
	}

	sourceKey := path.Base(sourcePath)
	extension := path.Ext(sourceKey)

	switch extension {
	case ".jpg", ".png", ".webp":
	default:
		return "", 0, status.Error(
			codes.NotFound,
			"image not available",
		)
	}

	sourceID, err := uuid.FromString(
		strings.TrimSuffix(sourceKey, extension),
	)
	if err != nil ||
		sourceID == uuid.Nil ||
		sourceKey != sourceID.String()+extension {
		return "", 0, status.Error(
			codes.NotFound,
			"image not available",
		)
	}

	expectedPath, err := storage.PublicPath(sourceKey)
	if err != nil {
		return "", 0, grpcerr.ToStatus(err)
	}

	if expectedPath != sourcePath {
		return "", 0, status.Error(
			codes.NotFound,
			"image not available",
		)
	}

	file, err := storage.GetFile(ctx, sourceKey)
	if err != nil {
		return "", 0, grpcerr.ToStatus(err)
	}
	defer file.Body.Close()

	if file.Size > maxSharedCopyImageBytes {
		return "", 0, status.Error(
			codes.ResourceExhausted,
			"image is too large",
		)
	}

	data, err := io.ReadAll(
		io.LimitReader(file.Body, maxSharedCopyImageBytes+1),
	)
	if err != nil {
		return "", 0, grpcerr.ToStatus(err)
	}

	if len(data) > maxSharedCopyImageBytes {
		return "", 0, status.Error(
			codes.ResourceExhausted,
			"image is too large",
		)
	}

	contentType := http.DetectContentType(data)

	switch contentType {
	case "image/jpeg", "image/png", "image/webp":
	default:
		return "", 0, status.Error(
			codes.NotFound,
			"image not available",
		)
	}

	targetKey := uuid.NewV4().String() +
		sharedCopyFileExtensions[contentType]

	targetPath, err := storage.PublicPath(targetKey)
	if err != nil {
		return "", 0, grpcerr.ToStatus(err)
	}

	if err := uploads.put(
		ctx,
		storage,
		targetKey,
		data,
		contentType,
	); err != nil {
		return "", 0, grpcerr.ToStatus(err)
	}

	return targetPath, len(data), nil
}
