package validation

import (
	"strings"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func RequireVersion(what string, v int64) error {
	if v <= 0 {
		return apperr.InvalidInput("修改%s必須帶讀取時的版本（etag）", what)
	}
	return nil
}

func RequireText(field, label, v string) error {
	if strings.TrimSpace(v) == "" {
		return apperr.InvalidInputOn([]string{field}, "%s 必填", label)
	}
	return nil
}
