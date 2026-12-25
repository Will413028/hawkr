package app

import (
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/config"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
)

func TestDeployedEnvironmentsRefuseDeepSeekModels(t *testing.T) {
	for name, tc := range map[string]struct {
		env     map[string]string
		refused bool
	}{
		"部署環境採購用 DeepSeek":   {map[string]string{"LLM_PROCUREMENT_MODEL": llm.DeepSeekFlash, "DEEPSEEK_API_KEY": "k"}, true},
		"部署環境助理用 DeepSeek":   {map[string]string{"LLM_ASSISTANT_MODEL": llm.DeepSeekV4Pro}, true},
		"部署環境只放 DeepSeek 金鑰": {map[string]string{"DEEPSEEK_API_KEY": "k"}, false},
		"部署環境指定 Gemini":      {map[string]string{"LLM_PROCUREMENT_MODEL": llm.DefaultModel}, false},
		"本機用 DeepSeek":       {map[string]string{"HAWKR_DEV": "1", "LLM_PROCUREMENT_MODEL": llm.DeepSeekFlash}, false},
	} {
		e := config.FromMap(tc.env)
		requireApprovedLLMProviders(e, llm.ReadConfig(e))
		err := e.Err()
		if refused := err != nil && strings.Contains(err.Error(), "DeepSeek"); refused != tc.refused {
			t.Errorf("%s：拒絕啟動 = %v（err = %v），要 %v", name, refused, err, tc.refused)
		}
	}
}
