package rpc

import (
	"context"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func localizedOf(t *testing.T, ce *connect.Error) (string, string) {
	t.Helper()
	for _, d := range ce.Details() {
		v, err := d.Value()
		if err != nil {
			t.Fatal(err)
		}
		if lm, ok := v.(*errdetails.LocalizedMessage); ok {
			return lm.GetLocale(), lm.GetMessage()
		}
	}
	t.Fatal("沒有 LocalizedMessage")
	return "", ""
}

func TestAReasonErrorKeepsTheDeveloperMessageAcrossLocalesAndLocalizesTheSentence(t *testing.T) {
	err := apperr.InvalidInput("the idempotency key was reused with a different request").WithReason(apperr.ReasonIdempotencyKeyReused)
	zh := ConnectError(uitext.WithLocale(context.Background(), uitext.ZhTW), err)
	en := ConnectError(uitext.WithLocale(context.Background(), uitext.EN), err)
	if zh.Message() != "the idempotency key was reused with a different request" || en.Message() != zh.Message() {
		t.Fatalf("Status.message zh-TW=%q en=%q，預期兩個語系都是英文開發者訊息", zh.Message(), en.Message())
	}
	zl, zt := localizedOf(t, zh)
	el, et := localizedOf(t, en)
	if zl != "zh-TW" || zt != "這個請求已用不同的內容送出過，請重新操作。" {
		t.Errorf("zh-TW LocalizedMessage = %q %q", zl, zt)
	}
	if el != "en" || et != "This request was already sent with different content. Please start the action again." {
		t.Errorf("en LocalizedMessage = %q %q", el, et)
	}
}

func TestAReasonWithoutASentenceFallsBackToTheMessage(t *testing.T) {
	err := apperr.FailedPrecondition("商品已經被修改").WithReason(apperr.ReasonSellerSuspended)
	ce := ConnectError(uitext.WithLocale(context.Background(), uitext.EN), err)
	if ce.Message() != "商品已經被修改" {
		t.Fatalf("Status.message = %q", ce.Message())
	}
	if _, text := localizedOf(t, ce); text != "商品已經被修改" {
		t.Fatalf("沒有句子時 LocalizedMessage = %q，預期暫用 Message", text)
	}
}

func TestAnErrorWithoutAReasonKeepsTheCurrentLocalizedText(t *testing.T) {
	err := apperr.NotFound("%s", uitext.Message{Text: "找不到商品", Locale: uitext.ZhTW})
	ce := ConnectError(uitext.WithLocale(context.Background(), uitext.EN), err)
	locale, text := localizedOf(t, ce)
	if ce.Message() != "找不到商品" || locale != "zh-TW" || text != "找不到商品" {
		t.Fatalf("無 reason 的錯誤 = %q %q %q", ce.Message(), locale, text)
	}
}

func TestProcurementReasonsRenderTheirSentencePerLocale(t *testing.T) {
	err := apperr.ResourceExhausted(0, "agent quota for the period is exhausted").
		WithReason(apperr.ReasonAgentMonthlyQuotaExceeded).
		WithMetadata("remaining", "0").
		WithMetadata("resetTime", "2026-12-31T16:00:00Z")
	zh := ConnectError(uitext.WithLocale(context.Background(), uitext.ZhTW), err)
	en := ConnectError(uitext.WithLocale(context.Background(), uitext.EN), err)
	if zh.Message() != "agent quota for the period is exhausted" || en.Message() != zh.Message() {
		t.Fatalf("Status.message zh-TW=%q en=%q", zh.Message(), en.Message())
	}
	if _, text := localizedOf(t, zh); text != "本期的 Hawkr Agent 使用額度已用完，下一期開始後再試。" {
		t.Errorf("zh-TW = %q", text)
	}
	if _, text := localizedOf(t, en); text != "You have used up this period's Hawkr Agent quota. Please try again when the next period starts." {
		t.Errorf("en = %q", text)
	}
}
