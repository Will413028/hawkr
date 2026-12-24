package registry

import (
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func categoryLabel(l uitext.Locale, c policy.Category) (uitext.Message, error) {
	label, ok := uitext.For(l).CommonPolicyCategory(string(c))
	if !ok {
		return uitext.Message{}, fmt.Errorf("政策分類 %q 沒有顯示文字", c)
	}
	return label, nil
}
