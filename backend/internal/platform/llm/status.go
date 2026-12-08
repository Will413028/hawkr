package llm

import (
	"errors"

	"github.com/openai/openai-go/v3"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/model/openaimodel"
	"google.golang.org/genai"
)

func HTTPStatus(err error) (code int, ok bool) {
	var oe *openai.Error
	if errors.As(err, &oe) {
		return oe.StatusCode, true
	}
	var ge genai.APIError
	if errors.As(err, &ge) {
		return ge.Code, true
	}
	var gp *genai.APIError
	if errors.As(err, &gp) && gp != nil {
		return gp.Code, true
	}
	return 0, false
}

func FinishDetail(resp *model.LLMResponse) string {
	if resp == nil {
		return ""
	}
	detail, _ := resp.CustomMetadata[openaimodel.FinishMessageKey].(string)
	return detail
}
