package measure

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

func TestTakedownFindingMustApplyToEveryContentKind(t *testing.T) {
	product := []sanction.TakedownContent{{ContentRef: contentkind.ContentRef{Kind: contentkind.Product}}}
	mixed := append(append([]sanction.TakedownContent{}, product...), sanction.TakedownContent{ContentRef: contentkind.ContentRef{Kind: contentkind.Post}})
	if !findingAppliesToContents(policy.FoodSafety, product) {
		t.Fatal("FOOD_SAFETY 必須適用於 PRODUCT")
	}
	if findingAppliesToContents(policy.FoodSafety, mixed) {
		t.Fatal("FOOD_SAFETY 不適用於混合 PRODUCT 與 POST 的每一則內容")
	}
	if findingAppliesToContents(policy.Harassment, product) {
		t.Fatal("HARASSMENT 不適用於 PRODUCT")
	}
	if findingAppliesToContents(policy.MisleadingInfo, mixed) != true {
		t.Fatal("MISLEADING_INFO 必須適用於 PRODUCT 與 POST")
	}
	if findingAppliesToContents(policy.Fraud, nil) {
		t.Fatal("空內容清單不可通過適用檢查")
	}
}
