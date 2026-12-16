package characterization

import (
	"context"

	ch "github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
)

type Variant int

const (
	Legacy Variant = iota

	Monolith
)

type UploadInput struct {
	Filename    string
	ContentType string

	FileSize string
	IsSecure bool
}

type UploadSession struct {
	ID string

	UploadURL string

	ExpiresIn string
	IsSecure  bool
}

type CompletedSession struct {
	StagedToken string
	PreviewURL  string

	State string
}

type Driver interface {
	Variant() Variant
	CreateUploadSession(ctx context.Context, c ch.Caller, in UploadInput) (UploadSession, error)
	CompleteUploadSession(ctx context.Context, c ch.Caller, sessionID string) (CompletedSession, error)
}

type SecureSession struct {
	Token      string
	ChunkSize  int
	ChunkCount int
}

type MonolithDriver interface {
	Driver
	BeginSecureUpload(ctx context.Context, c ch.Caller, size int64) (SecureSession, error)

	PutSecureChunk(ctx context.Context, c ch.Caller, token string, index int, data []byte) (int, error)
}
