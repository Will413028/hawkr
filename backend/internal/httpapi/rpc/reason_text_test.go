package rpc

import (
	"context"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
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
	err := apperr.FailedPrecondition("商品已經被修改").WithReason(apperr.ReasonCartLineLimitReached)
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

func TestSellerIdentityAndSuspensionReasonsRenderTheirSentencePerLocale(t *testing.T) {
	for _, tc := range []struct {
		reason apperr.Reason
		zh, en string
	}{
		{apperr.ReasonAccountHasStore, "這個帳號擁有商店，不能停權。請先處理店家（措施或關店），再停權帳號。", "This account owns a store and cannot be suspended. Handle the store first (an enforcement action or closing it), then suspend the account."},
		{apperr.ReasonAgreementOutdated, "文件已更新，請重新閱讀並同意後再送出。", "The documents have been updated. Please review and accept them again before submitting."},
		{apperr.ReasonContactEmailRequired, "請先填寫聯絡信箱，再送出申請。", "Add a contact email before submitting your application."},
		{apperr.ReasonContentTakedownActive, "這則內容已經有生效中的下架措施；請在該措施上操作，或先撤銷它。", "This content already has an active takedown. Work on that action, or revoke it first."},
		{apperr.ReasonIdentityAlreadyLinked, "這個登入方式已連結到另一個帳號，請改用那個帳號登入，或換一個登入方式。", "This sign-in method is already linked to another account. Sign in with that account, or use a different sign-in method."},
		{apperr.ReasonProspectMatchFound, "聯絡方式與其他業者相同，請確認是否為同一家。", "These contact details match other prospects. Please check whether they are the same business."},
		{apperr.ReasonReauthenticationRequired, "這個操作需要你重新登入確認身分，請重新登入後再試。", "This action needs you to sign in again to confirm your identity. Please sign in again and retry."},
		{apperr.ReasonProspectTaxIDHeld, "這個統一編號已被另一個業者使用。", "This tax ID is already used by another prospect."},
		{apperr.ReasonSellerRequirementMissing, "目前還不符合執行這個操作的條件，請補齊後再試。", "You do not meet the requirements for this action yet. Please complete them and try again."},
		{apperr.ReasonSellerSuspended, "賣家帳號停權中，無法執行此操作。", "Your seller account is suspended, so this action is not available."},
		{apperr.ReasonShippingFeeNotConfigured, "店家還沒有設定運費，請先設定運費。", "This store has not set up shipping fees yet. Please set them up first."},
		{apperr.ReasonStoreOpeningSuspended, "帳號停權中，解除停權前不能開店。", "Your account is suspended. You cannot open a store until the suspension is lifted."},
		{apperr.ReasonStoreOpeningTerminated, "此帳號因終止合作（第 21.3 條）不能重新開店。如有異議，可對該終止提出申覆。", "This account cannot open a store again because the partnership was terminated (Section 21.3). If you disagree, you can appeal the termination."},
		{apperr.ReasonVersionConflict, "這筆資料已被修改過，或已經存在。請重新載入最新內容後再試。", "This item has been changed or already exists. Please reload the latest version and try again."},
	} {
		err := apperr.FailedPrecondition("developer message").WithReason(tc.reason)
		zh := ConnectError(uitext.WithLocale(context.Background(), uitext.ZhTW), err)
		en := ConnectError(uitext.WithLocale(context.Background(), uitext.EN), err)
		if zh.Message() != "developer message" || en.Message() != zh.Message() {
			t.Errorf("%s Status.message zh-TW=%q en=%q", tc.reason, zh.Message(), en.Message())
		}
		if _, text := localizedOf(t, zh); text != tc.zh {
			t.Errorf("%s zh-TW = %q", tc.reason, text)
		}
		if _, text := localizedOf(t, en); text != tc.en {
			t.Errorf("%s en = %q", tc.reason, text)
		}
	}
}

func TestCatalogImageChatAndAssistantReasonsRenderTheirSentencePerLocale(t *testing.T) {
	for _, tc := range []struct {
		reason apperr.Reason
		zh, en string
	}{
		{apperr.ReasonRestockProductDiscontinued, "這個商品已停售，不接受補貨通知。", "This product has been discontinued and does not accept restock notifications."},
		{apperr.ReasonRestockSKUInStock, "這個規格目前有貨，不需要訂閱補貨通知。", "This option is in stock, so there is no need to subscribe to restock notifications."},
		{apperr.ReasonImageQuotaExceeded, "本週的修圖次數已用完。", "You have used all of this week's image edits."},
		{apperr.ReasonImageSafetyBlocked, "圖片或描述未通過安全性檢查，請換一張照片或修改描述。", "The image or prompt did not pass the safety check. Please use a different photo or change the prompt."},
		{apperr.ReasonImageRecitationBlocked, "產生的圖片與版權內容過於相似，請換一張照片。", "The result was too similar to copyrighted content. Please use a different photo."},
		{apperr.ReasonImageNotProduced, "這次沒有成功產生圖片，請再試一次。", "No image was produced this time. Please try again."},
		{apperr.ReasonAccountSuspended, "帳號停權中，無法執行這個操作。", "This account is suspended, so this action is not available."},
		{apperr.ReasonStoreClosed, "這家店已停止營業，無法使用聊天。", "This store is closed, so chat is not available."},
		{apperr.ReasonProductNotPurchasable, "這個商品目前無法購買。", "This product is not available to buy right now."},
		{apperr.ReasonProductNotPublished, "草稿沒有上架過，不能下架。", "A draft that was never published cannot be unpublished."},
		{apperr.ReasonProductHasActiveMeasure, "商品有進行中的下架措施，暫時不能重新上架。", "This product has an active enforcement action, so it cannot be listed again for now."},
		{apperr.ReasonContentMatchReviewPending, "這則內容正在審核中，審核完成前暫時無法發布。", "This content is under review and cannot be published until the review is complete."},
		{apperr.ReasonAssistantTurnInProgress, "這個對話還有一則回覆進行中，請等它結束再送出。", "This conversation still has a reply in progress. Please wait for it to finish before sending."},
	} {
		err := apperr.FailedPrecondition("developer message").WithReason(tc.reason)
		zh := ConnectError(uitext.WithLocale(context.Background(), uitext.ZhTW), err)
		en := ConnectError(uitext.WithLocale(context.Background(), uitext.EN), err)
		if zh.Message() != "developer message" || en.Message() != zh.Message() {
			t.Errorf("%s Status.message zh-TW=%q en=%q", tc.reason, zh.Message(), en.Message())
		}
		if _, text := localizedOf(t, zh); text != tc.zh {
			t.Errorf("%s zh-TW = %q", tc.reason, text)
		}
		if _, text := localizedOf(t, en); text != tc.en {
			t.Errorf("%s en = %q", tc.reason, text)
		}
	}
}

func TestStoreOpeningReasonSentencesEqualTheAvailabilityText(t *testing.T) {
	for blocker, reason := range map[seller.OpeningBlocker]apperr.Reason{
		seller.OpeningSuspended:  apperr.ReasonStoreOpeningSuspended,
		seller.OpeningTerminated: apperr.ReasonStoreOpeningTerminated,
	} {
		for _, locale := range []uitext.Locale{uitext.ZhTW, uitext.EN} {
			ce := ConnectError(uitext.WithLocale(context.Background(), locale), apperr.FailedPrecondition("developer message").WithReason(reason))
			if _, text := localizedOf(t, ce); text != blocker.Text(locale).Text {
				t.Errorf("%s %s：錯誤句子 %q 與可用性清單的句子 %q 不同", reason, locale, text, blocker.Text(locale).Text)
			}
		}
	}
}
