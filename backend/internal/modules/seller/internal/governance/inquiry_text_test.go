package governance

import (
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func TestInquiryNotFoundTextIsInTheCatalog(t *testing.T) {
	want, ok := uitext.For(uitext.ZhTW).CommonError("NOT_FOUND")
	if !ok || want.String() == "" || want.Lang() != uitext.ZhTW {
		t.Fatalf("目錄缺 common.error.NOT_FOUND 的 zh-TW 句子：%+v ok=%v", want, ok)
	}
	err := errInquiryNotFound(t.Context())
	if apperr.KindOf(err) != apperr.KindNotFound || !strings.Contains(errsentence.Of(err), want.String()) {
		t.Fatalf("err=%v，預期 not_found 與句子 %q", err, want.String())
	}
}
