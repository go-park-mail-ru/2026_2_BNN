package s3

import (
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

func (b *PublicBucket) DeleteFile(ctx context.Context, key string) error {
	return b.client.RemoveObject(ctx, b.bucket, key, minio.RemoveObjectOptions{})
}

func (b *PublicBucket) PublicPath(key string) (string, error) {
	return url.JoinPath("/", b.bucket, key)
}
