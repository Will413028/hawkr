package llm

import (
	"context"
	"fmt"
	"iter"
	"log/slog"
	"slices"
	"sort"

	"github.com/openai/openai-go/v3/option"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/model/gemini"
	"google.golang.org/adk/v2/model/openaimodel"
	"google.golang.org/genai"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/config"
)

type Provider string

const (
	Gemini   Provider = "gemini"
	DeepSeek Provider = "deepseek"
)

const (
	DefaultModel = "gemini-2.5-flash"

	DeepSeekFlash = "deepseek-flash"
	DeepSeekV4Pro = "deepseek-v4-pro"

	GeminiImage = "gemini-2.5-flash-image"

	deepSeekBaseURL = "https://api.deepseek.com"
)

type Role string

const (
	Assistant Role = "assistant"

	Procurement Role = "procurement"

	ImageAI Role = "imageai"
)

type Status string

const (
	StatusEnabled Status = "enabled"

	StatusNotConfigured Status = "not_configured"

	StatusDisabled Status = "disabled"

	StatusMisconfigured Status = "misconfigured"
)

var ErrDisabled = apperr.DeveloperOnly(apperr.KindUnavailable, "the AI assistant is not enabled")

type modelSpec struct {
	provider Provider
	baseURL  string
	image    bool
	options  func() []option.RequestOption
}

func deepSeekOptions() []option.RequestOption {
	return []option.RequestOption{
		option.WithMaxRetries(0),
		option.WithJSONSet("reasoning", map[string]string{"effort": "none"}),
	}
}

var registry = map[string]modelSpec{
	DefaultModel:  {provider: Gemini},
	GeminiImage:   {provider: Gemini, image: true},
	DeepSeekFlash: {provider: DeepSeek, baseURL: deepSeekBaseURL, options: deepSeekOptions},
	DeepSeekV4Pro: {provider: DeepSeek, baseURL: deepSeekBaseURL, options: deepSeekOptions},
}

var roleProviders = map[Role][]Provider{
	Assistant:   {Gemini},
	Procurement: {Gemini, DeepSeek},
	ImageAI:     {Gemini},
}

var roleDefaults = map[Role]string{ImageAI: GeminiImage}

func defaultModel(role Role) string {
	if name, ok := roleDefaults[role]; ok {
		return name
	}
	return DefaultModel
}

func roleAccepts(role Role, spec modelSpec) bool {
	return slices.Contains(roleProviders[role], spec.provider) && spec.image == (role == ImageAI)
}

func KnownModels() []string {
	names := make([]string, 0, len(registry))
	for name := range registry {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

type Config struct {
	GeminiAPIKey   string
	DeepSeekAPIKey string

	Models map[Role]string
}

func ReadConfig(e *config.Env) Config {
	return Config{
		GeminiAPIKey:   e.StringOr("GEMINI_API_KEY", ""),
		DeepSeekAPIKey: e.StringOr("DEEPSEEK_API_KEY", ""),
		Models: map[Role]string{
			Assistant:   e.StringOr("LLM_ASSISTANT_MODEL", ""),
			Procurement: e.StringOr("LLM_PROCUREMENT_MODEL", ""),
			ImageAI:     e.StringOr("LLM_IMAGEAI_MODEL", ""),
		},
	}
}

func (c Config) RolesUsing(p Provider) []Role {
	var roles []Role
	for role, name := range c.Models {
		if spec, ok := registry[name]; ok && spec.provider == p {
			roles = append(roles, role)
		}
	}
	slices.Sort(roles)
	return roles
}

func (c Config) apiKey(p Provider) string {
	if p == DeepSeek {
		return c.DeepSeekAPIKey
	}
	return c.GeminiAPIKey
}

func keyName(p Provider) string {
	if p == DeepSeek {
		return "DEEPSEEK_API_KEY"
	}
	return "GEMINI_API_KEY"
}

type Model struct {
	llm      model.LLM
	name     string
	provider Provider
	status   Status
}

func (m Model) LLM() model.LLM { return m.llm }

func (m Model) Name() string { return m.name }

func (m Model) Provider() Provider { return m.provider }

func (m Model) Status() Status { return m.status }
func (m Model) Enabled() bool  { return m.status == StatusEnabled }

func New(role Role, cfg Config, log *slog.Logger) Model {
	return build(role, cfg, log, "")
}

func NewModel(l model.LLM, name string, provider Provider) Model {
	return Model{llm: l, name: name, provider: provider, status: StatusEnabled}
}

func disabled(status Status) Model { return Model{llm: disabledLLM{}, status: status} }

func build(role Role, cfg Config, log *slog.Logger, baseURLOverride string) Model {
	if role == ImageAI {
		log.Error("ImageAI 角色沒有 ADK model，請用 NewImage，已停用", "role", role)
		return disabled(StatusMisconfigured)
	}
	name, spec, key, status := resolve(role, cfg, log)
	if status != StatusEnabled {
		return disabled(status)
	}
	llm, err := newClient(name, spec, key, baseURLOverride)
	if err != nil {
		log.Error("LLM client 建立失敗，已停用", "role", role, "model", name, "error", err)
		return disabled(StatusMisconfigured)
	}
	log.Info("LLM 已開通", "role", role, "model", name, "provider", spec.provider)
	return Model{llm: llm, name: name, provider: spec.provider, status: StatusEnabled}
}

func resolve(role Role, cfg Config, log *slog.Logger) (name string, spec modelSpec, key string, status Status) {
	name = cfg.Models[role]
	if name == "" {
		name = defaultModel(role)
	}
	spec, known := registry[name]
	if !known || !roleAccepts(role, spec) {
		log.Error("LLM 模型不在這個用途可用的登記表內，已停用",
			"role", role, "model", name, "known_models", KnownModels())
		return "", modelSpec{}, "", StatusMisconfigured
	}
	key = cfg.apiKey(spec.provider)
	if key == "" {
		if name == defaultModel(role) && cfg.Models[role] == "" {
			log.Warn("LLM 尚未開通：沒有 API key", "role", role, "missing_key", keyName(spec.provider))
			return "", modelSpec{}, "", StatusNotConfigured
		}
		log.Error("LLM 指定的 provider 缺 API key，已停用",
			"role", role, "model", name, "missing_key", keyName(spec.provider))
		return "", modelSpec{}, "", StatusMisconfigured
	}
	return name, spec, key, StatusEnabled
}

func newClient(name string, spec modelSpec, apiKey, baseURLOverride string) (model.LLM, error) {
	switch spec.provider {
	case Gemini:
		return gemini.NewModel(context.Background(), name, &genai.ClientConfig{APIKey: apiKey})
	case DeepSeek:
		baseURL := spec.baseURL
		if baseURLOverride != "" {
			baseURL = baseURLOverride
		}
		return openaimodel.NewModel(context.Background(), name, &openaimodel.ClientConfig{APIKey: apiKey, BaseURL: baseURL, Options: spec.options()})
	default:
		return nil, fmt.Errorf("llm：不認得的 provider %q", spec.provider)
	}
}

type disabledLLM struct{}

func (disabledLLM) Name() string { return "disabled" }

func (disabledLLM) Capabilities() model.Capabilities { return model.Capabilities{} }

func (disabledLLM) GenerateContent(context.Context, *model.LLMRequest, bool) iter.Seq2[*model.LLMResponse, error] {
	return func(yield func(*model.LLMResponse, error) bool) { yield(nil, ErrDisabled) }
}
