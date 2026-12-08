package storage

import (
	"context"
	"errors"
	"io"
	"time"
)

var ErrNotFound = errors.New("storage: object not found")

var ErrSizeMismatch = errors.New("storage: body length differs from declared size")

const DefaultContentType = "application/octet-stream"

const MaxPresignExpiry = 7 * 24 * time.Hour

type Store interface {
	PresignPut(ctx context.Context, in PresignPutInput) (PresignedPut, error)

	Get(ctx context.Context, key string) (io.ReadCloser, error)

	Head(ctx context.Context, key string) (ObjectInfo, error)

	Put(ctx context.Context, in PutInput) error

	Delete(ctx context.Context, key string) error

	List(ctx context.Context, prefix string) ([]string, error)
}

type PresignPutInput struct {
	Key           string
	ContentLength int64
	ContentType   string

	ContentMD5 string
	Expires    time.Duration
}

type PresignedPut struct {
	URL string

	Headers map[string]string
}

type ObjectInfo struct {
	Size         int64
	ContentType  string
	CacheControl string
}

type PutInput struct {
	Key         string
	Body        io.Reader
	Size        int64
	ContentType string
}
