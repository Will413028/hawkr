package buyeragent

import (
	"errors"
	"log/slog"
	"runtime/debug"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/toolutils"
	"google.golang.org/genai"

	assistantmodel "github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/model"
)

const (
	codeToolFailed          = "tool_failed"
	codeUpstreamUnavailable = "upstream_unavailable"
	codeOrderNotFound       = "order_not_found"
	codeForbidden           = "forbidden"
	codeInvalidArgument     = "invalid_argument"
	codeUnknownTool         = "unknown_tool"
	codeDelegateFailed      = "delegate_failed"
)

const (
	noteNoPackages           = "no_packages_in_transit"
	noteMorePackagesNotShown = "more_packages_not_shown"
)

type toolError struct {
	code  string
	cause error
}

func (e *toolError) Error() string { return e.code }
func (e *toolError) Unwrap() error { return e.cause }

func toolFail(code string, cause error) error { return &toolError{code: code, cause: cause} }

type ToolCall struct {
	Tool assistantmodel.Tool

	Name string

	Args map[string]any

	Failed bool
}

type callable interface {
	tool.Tool
	Declaration() *genai.FunctionDeclaration
	Run(ctx agent.Context, args any) (map[string]any, error)
}

type guardedTool struct {
	inner callable
	id    assistantmodel.Tool
	out   func(ToolCall)
	log   *slog.Logger
}

func (g *guardedTool) Name() string                            { return g.inner.Name() }
func (g *guardedTool) Description() string                     { return g.inner.Description() }
func (g *guardedTool) IsLongRunning() bool                     { return g.inner.IsLongRunning() }
func (g *guardedTool) Declaration() *genai.FunctionDeclaration { return g.inner.Declaration() }

func (g *guardedTool) ProcessRequest(_ agent.Context, req *model.LLMRequest) error {
	return toolutils.PackTool(req, g)
}

func (g *guardedTool) Run(ctx agent.Context, args any) (result map[string]any, err error) {
	call := ToolCall{Tool: g.id, Name: g.inner.Name()}
	if m, ok := args.(map[string]any); ok && len(m) > 0 {
		call.Args = cloneArgs(m)
	}
	defer func() {
		if r := recover(); r != nil {
			g.log.ErrorContext(ctx, "assistant.tool_panicked", "tool", call.Name, "panic", r, "stack", string(debug.Stack()))
			result, err = nil, toolFail(codeToolFailed, nil)
		}
		call.Failed = err != nil
		if g.out != nil {
			g.out(call)
		}
	}()
	result, err = g.inner.Run(ctx, args)
	if err != nil {
		var te *toolError
		if !errors.As(err, &te) {
			te = &toolError{code: codeToolFailed, cause: err}
		}
		g.log.WarnContext(ctx, "assistant.tool_failed", "tool", call.Name, "code", te.code, "error", errors.Unwrap(te))
		return nil, &toolError{code: te.code}
	}
	return result, nil
}

func cloneArgs(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = cloneValue(v)
	}
	return out
}

func cloneValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		return cloneArgs(x)
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = cloneValue(e)
		}
		return out
	default:
		return v
	}
}

func onToolError(log *slog.Logger, known map[string]bool) func(agent.Context, tool.Tool, map[string]any, error) (map[string]any, error) {
	return func(ctx agent.Context, t tool.Tool, _ map[string]any, err error) (map[string]any, error) {
		if _, guarded := t.(*guardedTool); guarded {
			return nil, err
		}
		if !known[t.Name()] {
			log.WarnContext(ctx, "assistant.unknown_tool_called", "tool", t.Name())
			return map[string]any{"error": codeUnknownTool}, nil
		}
		log.WarnContext(ctx, "assistant.specialist_failed", "tool", t.Name(), "error", err)
		return map[string]any{"error": codeDelegateFailed}, nil
	}
}
