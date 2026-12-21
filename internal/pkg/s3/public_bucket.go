package s3

import (
	"bnn/internal/models"
	"bytes"
	"context"
	"net/url"

	"github.com/minio/minio-go/v7"
)

type PublicBucket struct {
	client *minio.Client
	bucket string
}

func NewPublicBucket(ctx context.Context, client *minio.Client, bucket string) (*PublicBucket, error) {
	if err := EnsureBucket(ctx, client, bucket); err != nil {
		return nil, err
	}
	if err := AllowPublicRead(ctx, client, bucket); err != nil {
		return nil, err
	}
	return &PublicBucket{client: client, bucket: bucket}, nil
}

func (b *PublicBucket) PutFile(ctx context.Context, key string, data []byte, contentType string) error {
	_, err := b.client.PutObject(ctx, b.bucket, key, bytes.NewReader(data), int64(len(data)),
		minio.PutObjectOptions{ContentType: contentType})
	return err
}

func (b *PublicBucket) GetFile(
	ctx context.Context,
	key string,
) (models.File, error) {
	object, err := b.client.GetObject(
		ctx,
		b.bucket,
		key,
		minio.GetObjectOptions{},
	)
	if err != nil {
		return models.File{}, err
	}

	info, err := object.Stat()
	if err != nil {
		_ = object.Close()

		if minio.ToErrorResponse(err).Code == "NoSuchKey" {
			return models.File{}, models.ErrAttachmentNotFound
		}

		return models.File{}, err
	}

	return models.File{
		Body:        object,
		ContentType: info.ContentType,
		Size:        info.Size,
	}, nil
}

func (b *PublicBucket) DeleteFile(ctx context.Context, key string) error {
	return b.client.RemoveObject(ctx, b.bucket, key, minio.RemoveObjectOptions{})
}

func (b *PublicBucket) PublicPath(key string) (string, error) {
	return url.JoinPath("/", b.bucket, key)
}
