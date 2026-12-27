package registry

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func TestBuyerRestrictionTextsSayWhatIsBlockedAndWhatStays(t *testing.T) {
	e, ok := Lookup("buyer_restricted")
	if !ok {
		t.Fatal("buyer_restricted 沒有註冊")
	}
	raw, err := json.Marshal(BuyerRestrictedParams{AccountID: 42, RestrictionID: exampleSuspensionID, Category: "SPAM", RestrictedAt: exampleAt})
	if err != nil {
		t.Fatal(err)
	}
	got, err := e.Render(uitext.ZhTW, raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"不能下單", "寫評價", "聊天", "既有訂單的收貨、售後、付款與取消不受影響"} {
		if !strings.Contains(got.Body, want) {
			t.Errorf("內文缺少 %q：%s", want, got.Body)
		}
	}
}
