package governance

import (
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestOwnsInquiryOnlyForTheStoresAccount(t *testing.T) {
	for name, c := range map[string]struct {
		storeAccount ids.AccountID
		caller       ids.AccountID
		want         bool
	}{
		"同一個帳號":   {idfixture.Account(7), idfixture.Account(7), true},
		"別的帳號":    {idfixture.Account(7), idfixture.Account(8), false},
		"帳號是 0":   {idfixture.Account(0), ids.AccountID{}, false},
		"店家帳號為 0": {idfixture.Account(0), idfixture.Account(7), false},
	} {
		if got := ownsInquiry(c.storeAccount, c.caller); got != c.want {
			t.Errorf("%s：got=%v", name, got)
		}
	}
}

func TestSellerReplyBlockTextCoversEveryBlockInBothLocales(t *testing.T) {
	for _, b := range sanction.InquiryBlockValues() {
		for _, l := range []uitext.Locale{uitext.ZhTW, uitext.EN} {
			if sellerInquiryBlockText(l, b).String() == "" {
				t.Errorf("%s 在 %s 沒有句子", b, l)
			}
		}
	}
	if sellerInquiryBlockText(uitext.EN, sanction.InquiryBlockReplied).String() == sellerInquiryBlockText(uitext.ZhTW, sanction.InquiryBlockReplied).String() {
		t.Error("en 與 zh-TW 的句子相同，en 沒有翻譯")
	}
	if err := sellerReplyBlocked(uitext.ZhTW, nil); err != nil {
		t.Fatalf("沒有原因：%v", err)
	}
	err := sellerReplyBlocked(uitext.ZhTW, sanction.CaseInquiry{Withdrawn: &sanction.InquiryWithdrawal{}}.Availability().RecordReply)
	if apperr.KindOf(err) != apperr.KindFailedPrecondition || !strings.Contains(errsentence.Of(err), sellerInquiryBlockText(uitext.ZhTW, sanction.InquiryBlockWithdrawn).String()) {
		t.Fatalf("err=%v", err)
	}
	err = sellerReplyBlocked(uitext.ZhTW, sanction.CaseInquiry{Reply: &sanction.InquiryReply{}}.Availability().RecordReply)
	if apperr.KindOf(err) != apperr.KindFailedPrecondition || !strings.Contains(errsentence.Of(err), sellerInquiryBlockText(uitext.ZhTW, sanction.InquiryBlockReplied).String()) {
		t.Fatalf("err=%v", err)
	}
}

func TestOverdueDoesNotBlockTheReply(t *testing.T) {
	if blocks := (sanction.CaseInquiry{}).Availability().RecordReply; len(blocks) != 0 {
		t.Fatalf("blocks=%v", blocks)
	}
}
