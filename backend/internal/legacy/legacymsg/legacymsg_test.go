package legacymsg

import (
	"fmt"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func TestOfShowsTheUserSentenceAndNeverTheCatalogKey(t *testing.T) {
	user := apperr.ForUser(apperr.KindNotFound, uitext.TestMessage(uitext.ZhTW, "找不到地址"))
	if got := Of(fmt.Errorf("read: %w", user)); got != "找不到地址" {
		t.Errorf("使用者句 = %q", got)
	}
	developer := apperr.DeveloperOnly(apperr.KindNotFound, "account is deleted")
	if got := Of(developer); got != developer.Error() {
		t.Errorf("開發者訊息 = %q", got)
	}
}
