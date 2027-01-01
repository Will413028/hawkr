package llm

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"google.golang.org/genai"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

var ErrImageDisabled = apperr.DeveloperOnly(apperr.KindUnavailable, "AI image editing is not enabled")

const imageCallTimeout = 60 * time.Second

type ImageRequest struct {
	Image    []byte
	MimeType string
	Prompt   string
}

type ImageResult struct {
	Image        []byte
	MimeType     string
	FinishReason string
	BlockReason  string
}

type imageGenerator interface {
	GenerateImage(ctx context.Context, req ImageRequest) (ImageResult, error)
}

type ImageModel struct {
	gen     imageGenerator
	name    string
	status  Status
	timeout time.Duration
}

func (m ImageModel) Configured() bool { return m.gen != nil }

func (m ImageModel) GenerateImage(ctx context.Context, req ImageRequest) (ImageResult, error) {
	return m.bounded().GenerateImage(ctx, req)
}

func (m ImageModel) bounded() boundedImage {
	t := m.timeout
	if t <= 0 {
		t = imageCallTimeout
	}
	return boundedImage{inner: m.gen, timeout: t}
}

func (m ImageModel) withTimeout(d time.Duration) ImageModel {
	m.timeout = d
	return m
}

type boundedImage struct {
	inner   imageGenerator
	timeout time.Duration
}

func (b boundedImage) GenerateImage(ctx context.Context, req ImageRequest) (ImageResult, error) {
	ctx, cancel := context.WithTimeout(ctx, b.timeout)
	defer cancel()
	return b.inner.GenerateImage(ctx, req)
}

func (m ImageModel) Name() string { return m.name }

func (m ImageModel) Status() Status { return m.status }
func (m ImageModel) Enabled() bool  { return m.status == StatusEnabled }

func NewImage(cfg Config, log *slog.Logger) ImageModel {
	return buildImage(cfg, log, "")
}

func DisabledImage() ImageModel { return disabledImage(StatusDisabled) }

func disabledImage(status Status) ImageModel {
	return ImageModel{gen: disabledImageGenerator{}, status: status}
}

func buildImage(cfg Config, log *slog.Logger, baseURLOverride string) ImageModel {
	name, _, key, status := resolve(ImageAI, cfg, log)
	if status != StatusEnabled {
		return disabledImage(status)
	}
	cc := &genai.ClientConfig{APIKey: key, Backend: genai.BackendGeminiAPI}
	if baseURLOverride != "" {
		cc.HTTPOptions = genai.HTTPOptions{BaseURL: baseURLOverride}
	}
	client, err := genai.NewClient(context.Background(), cc)
	if err != nil {
		log.Error("llm.client_create_failed", "role", ImageAI, "model", name, "error", err)
		return disabledImage(StatusMisconfigured)
	}
	log.Info("llm.enabled", "role", ImageAI, "model", name, "provider", Gemini)
	return ImageModel{gen: genaiImage{client: client, name: name}, name: name, status: StatusEnabled}
}

type genaiImage struct {
	client *genai.Client
	name   string
}

func (g genaiImage) GenerateImage(ctx context.Context, req ImageRequest) (ImageResult, error) {
	contents := []*genai.Content{genai.NewContentFromParts([]*genai.Part{
		genai.NewPartFromBytes(req.Image, req.MimeType),
		genai.NewPartFromText(req.Prompt),
	}, genai.RoleUser)}
	resp, err := g.client.Models.GenerateContent(ctx, g.name, contents, &genai.GenerateContentConfig{ResponseModalities: []string{"IMAGE"}})
	if err != nil {
		return ImageResult{}, err
	}
	return imageResult(resp), nil
}

func imageResult(resp *genai.GenerateContentResponse) ImageResult {
	var out ImageResult
	if resp.PromptFeedback != nil {
		out.BlockReason = string(resp.PromptFeedback.BlockReason)
	}
	if len(resp.Candidates) == 0 {
		return out
	}
	c := resp.Candidates[0]
	out.FinishReason = string(c.FinishReason)
	if c.Content == nil {
		return out
	}
	for _, p := range c.Content.Parts {
		if p != nil && p.InlineData != nil && len(p.InlineData.Data) > 0 && strings.HasPrefix(p.InlineData.MIMEType, "image/") {
			out.Image, out.MimeType = p.InlineData.Data, p.InlineData.MIMEType
			break
		}
	}
	return out
}

type disabledImageGenerator struct{}

func (disabledImageGenerator) GenerateImage(context.Context, ImageRequest) (ImageResult, error) {
	return ImageResult{}, ErrImageDisabled
}
