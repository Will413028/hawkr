package characterization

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

type SecureSession struct {
	Token      string
	ChunkSize  int
	ChunkCount int
}
