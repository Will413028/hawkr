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
	err := apperr.DeveloperOnly(apperr.KindInvalidInput, "the idempotency key was reused with a different request").WithReason(apperr.ReasonIdempotencyKeyReused)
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

func TestAReasonThatCannotRenderPanicsInTestMode(t *testing.T) {
	for name, err := range map[string]error{
		"missing metadata": apperr.DeveloperOnly(apperr.KindFailedPrecondition, "only some left").WithReason(apperr.ReasonInsufficientStock),
		"non numeric":      apperr.DeveloperOnly(apperr.KindFailedPrecondition, "only some left").WithReason(apperr.ReasonInsufficientStock).WithMetadata("availableQuantity", "many"),
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s：產不出句子要 panic", name)
				}
			}()
			_ = ConnectError(context.Background(), err)
		}()
	}
}

func TestAReasonThatCannotRenderFallsBackToTheGenericSentenceInProduction(t *testing.T) {
	failOnUnrendered = func() bool { return false }
	t.Cleanup(func() { failOnUnrendered = testing.Testing })
	err := apperr.DeveloperOnly(apperr.KindFailedPrecondition, "only some left").WithReason(apperr.ReasonInsufficientStock)
	c := toConnect(uitext.WithLocale(context.Background(), uitext.EN), err)
	if !c.internal || c.unrendered != apperr.ReasonInsufficientStock {
		t.Fatalf("internal = %v、unrendered = %v", c.internal, c.unrendered)
	}
	if _, text := localizedOf(t, c.err); text != CommonText(uitext.WithLocale(context.Background(), uitext.EN), connect.CodeInternal).String() {
		t.Fatalf("LocalizedMessage = %q，預期通用的 Internal 句", text)
	}
}

func TestALocalizedMessageComesFromTheReasonSentenceNotTheMessage(t *testing.T) {
	err := apperr.DeveloperOnly(apperr.KindFailedPrecondition, "only some left").WithReason(apperr.ReasonInsufficientStock).WithMetadata("availableQuantity", "3")
	ce := ConnectError(uitext.WithLocale(context.Background(), uitext.EN), err)
	if _, text := localizedOf(t, ce); text != "Only 3 left in stock" {
		t.Fatalf("LocalizedMessage = %q", text)
	}
}

func TestAnErrorWithoutAReasonKeepsTheCurrentLocalizedText(t *testing.T) {
	err := apperr.ForUser(apperr.KindNotFound, uitext.TestMessage(uitext.ZhTW, "找不到商品"))
	ce := ConnectError(uitext.WithLocale(context.Background(), uitext.EN), err)
	locale, text := localizedOf(t, ce)
	if ce.Message() != "test_message" || locale != "zh-TW" || text != "找不到商品" {
		t.Fatalf("無 reason 的錯誤 = %q %q %q", ce.Message(), locale, text)
	}
}

func TestProcurementReasonsRenderTheirSentencePerLocale(t *testing.T) {
	err := apperr.DeveloperOnly(apperr.KindResourceExhausted, "agent quota for the period is exhausted").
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
		{apperr.ReasonAccountHasStore, "這個帳號擁有商店，不能停權。要限制它以買家身分做的事，請改用買家限制；要處置店家，請用店家措施或關店。", "This account owns a store and cannot be suspended. To limit what it does as a buyer, use a buyer restriction; to act on the store, use an enforcement action or close it."},
		{apperr.ReasonBuyerRestricted, "你的買家功能受到限制，無法執行這個操作。", "Your buying features are restricted, so this action is not available."},
		{apperr.ReasonAgreementOutdated, "文件已更新，請重新閱讀並同意後再送出。", "The documents have been updated. Please review and accept them again before submitting."},
		{apperr.ReasonContactEmailRequired, "請先填寫聯絡信箱，再送出申請。", "Add a contact email before submitting your application."},
		{apperr.ReasonContentTakedownActive, "這則內容已經有生效中的下架措施；請在該措施上操作，或先撤銷它。", "This content already has an active takedown. Work on that action, or revoke it first."},
		{apperr.ReasonIdentityAlreadyLinked, "這個登入方式已連結到另一個帳號，請改用那個帳號登入，或換一個登入方式。", "This sign-in method is already linked to another account. Sign in with that account, or use a different sign-in method."},
		{apperr.ReasonProspectMatchFound, "聯絡方式與其他業者相同，請確認是否為同一家。", "These contact details match other prospects. Please check whether they are the same business."},
		{apperr.ReasonReauthenticationRequired, "這個操作需要你重新登入確認身分，請重新登入後再試。", "This action needs you to sign in again to confirm your identity. Please sign in again and retry."},
		{apperr.ReasonProspectTaxIDHeld, "這個統一編號已被另一個業者使用。", "This tax ID is already used by another prospect."},
		{apperr.ReasonSellerRequirementMissing, "目前還不符合執行這個操作的條件，請補齊後再試。", "You do not meet the requirements for this action yet. Please complete them and try again."},
		{apperr.ReasonSellerSuspended, "賣家帳號停權中，無法執行此操作。", "Your seller account is suspended, so this action is not available."},
		{apperr.ReasonShippingFeeNotConfigured, "這家店還沒有設定運費，設定完成後才能上架或下單。", "This store has not set up shipping fees yet. Products can be listed or ordered once they are set."},
		{apperr.ReasonStoreOpeningSuspended, "帳號停權中，解除停權前不能開店。", "Your account is suspended. You cannot open a store until the suspension is lifted."},
		{apperr.ReasonStoreOpeningTerminated, "此帳號因終止合作不能重新開店。如有異議，可對該終止提出申覆。", "This account cannot open a store again because the partnership was terminated. If you disagree, you can appeal the termination."},
		{apperr.ReasonVersionConflict, "這筆資料已有較新的版本。請查看最新內容，確認後再送出。", "A newer version of this item exists. Review the latest version, then submit again."},
	} {
		err := apperr.DeveloperOnly(apperr.KindFailedPrecondition, "developer message").WithReason(tc.reason)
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
		err := apperr.DeveloperOnly(apperr.KindFailedPrecondition, "developer message").WithReason(tc.reason)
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

func TestCouponCrmImAndReviewReasonsRenderTheirSentencePerLocale(t *testing.T) {
	for _, tc := range []struct {
		reason apperr.Reason
		zh, en string
	}{
		{apperr.ReasonChatBlocked, "目前無法在這個對話傳送訊息。", "This conversation cannot send messages right now."},
		{apperr.ReasonReceiverDeleted, "對方的帳號已刪除，無法傳送訊息。", "The recipient's account has been deleted, so the message cannot be sent."},
		{apperr.ReasonSelfMessageNotAllowed, "不能傳訊息給自己。", "You cannot send a message to yourself."},
		{apperr.ReasonReviewAlreadyExists, "這個商品已經評價過了。", "This item has already been reviewed."},
		{apperr.ReasonOrderNotReviewable, "已完成且未全額退款的訂單才能評價。", "Only completed orders that were not fully refunded can be reviewed."},
		{apperr.ReasonReviewWindowExpired, "已超過評價期限。", "The review period has ended."},
		{apperr.ReasonReviewItemHasNoProduct, "這個訂單項目沒有對應的商品，無法評價。", "This order item has no product, so it cannot be reviewed."},
		{apperr.ReasonReviewHidden, "這則評價已被平台隱藏，無法回覆。", "This review has been hidden by the platform, so it cannot be replied to."},
		{apperr.ReasonReviewReplyTakenDown, "這則評價的回覆已被平台移除，目前無法再回覆。", "The reply to this review was removed by the platform, so it cannot be replied to again."},
		{apperr.ReasonCrmTagNameTaken, "這個標籤名稱已經存在。", "A tag with this name already exists."},
		{apperr.ReasonCrmStoreTagLimit, "這家店的標籤數量已達上限，無法再新增。", "This store has reached its tag limit, so no more tags can be added."},
		{apperr.ReasonCrmCustomerTagLimit, "這位客戶的標籤數量已達上限，無法再新增。", "This customer has reached the tag limit, so no more tags can be added."},
		{apperr.ReasonCouponCampaignNotActive, "這個優惠活動目前沒有進行。", "This coupon campaign is not active."},
		{apperr.ReasonCouponOutsideWindow, "現在不在這個優惠活動的期間內。", "The current time is outside this coupon campaign's period."},
		{apperr.ReasonCouponNotEligible, "這個帳號不符合這個優惠活動的資格。", "This account is not eligible for this coupon campaign."},
		{apperr.ReasonCouponStoreSuspended, "發行這個優惠活動的店家目前無法使用優惠券。", "The store that issued this coupon campaign cannot offer coupons right now."},
		{apperr.ReasonCouponIssueLimitReached, "這個優惠活動的優惠券已經發完。", "All coupons for this campaign have been issued."},
		{apperr.ReasonCouponQuotaExceeded, "這家店同時進行的優惠活動數已達上限。", "This store has reached its limit of concurrent coupon campaigns."},
		{apperr.ReasonCouponStoreNotFound, "找不到這家店。", "Store not found."},
		{apperr.ReasonCouponStoreNotPublic, "這家店還沒有公開，無法建立優惠活動。", "This store is not public yet, so a coupon campaign cannot be created."},
	} {
		err := apperr.DeveloperOnly(apperr.KindFailedPrecondition, "developer message").WithReason(tc.reason)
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
		seller.OpeningSuspended:       apperr.ReasonStoreOpeningSuspended,
		seller.OpeningTerminated:      apperr.ReasonStoreOpeningTerminated,
		seller.OpeningBuyerRestricted: apperr.ReasonBuyerRestricted,
	} {
		for _, locale := range []uitext.Locale{uitext.ZhTW, uitext.EN} {
			ce := ConnectError(uitext.WithLocale(context.Background(), locale), apperr.DeveloperOnly(apperr.KindFailedPrecondition, "developer message").WithReason(reason))
			if _, text := localizedOf(t, ce); text != blocker.Text(locale).String() {
				t.Errorf("%s %s：錯誤句子 %q 與可用性清單的句子 %q 不同", reason, locale, text, blocker.Text(locale).String())
			}
		}
	}
}

func TestCartAndAssistantReasonsRenderTheirSentencePerLocale(t *testing.T) {
	for _, tc := range []struct {
		err    *apperr.Error
		zh, en string
	}{
		{apperr.DeveloperOnly(apperr.KindFailedPrecondition, "sold out").WithReason(apperr.ReasonOutOfStock), "這個商品規格已經售完", "This item is sold out"},
		{apperr.DeveloperOnly(apperr.KindFailedPrecondition, "short").WithReason(apperr.ReasonInsufficientStock).WithMetadata("availableQuantity", "3"), "這個商品規格目前只剩 3 件", "Only 3 left in stock"},
		{apperr.DeveloperOnly(apperr.KindFailedPrecondition, "full").WithReason(apperr.ReasonCartLineLimitReached).WithMetadata("max", "100"), "購物車最多放 100 種規格，請先移除一些再加入", "Your cart can hold at most 100 items. Remove some before adding more."},
		{apperr.DeveloperOnly(apperr.KindUnavailable, "failed").WithReason(apperr.ReasonAssistantTurnFailed), "這次回覆沒有完成，請重新送出。", "This reply didn't finish. Please send your message again."},
		{apperr.DeveloperOnly(apperr.KindVersionConflict, "stale"), "這筆資料已有較新的版本。請查看最新內容，確認後再送出。", "A newer version of this item exists. Review the latest version, then submit again."},
	} {
		zh := ConnectError(uitext.WithLocale(context.Background(), uitext.ZhTW), tc.err)
		en := ConnectError(uitext.WithLocale(context.Background(), uitext.EN), tc.err)
		if _, text := localizedOf(t, zh); text != tc.zh {
			t.Errorf("zh-TW %s = %q", tc.err.Reason, text)
		}
		if _, text := localizedOf(t, en); text != tc.en {
			t.Errorf("en %s = %q", tc.err.Reason, text)
		}
	}
}

func TestCheckoutReasonsRenderTheirSentencePerLocale(t *testing.T) {
	for _, tc := range []struct {
		reason apperr.Reason
		zh, en string
	}{
		{apperr.ReasonCheckoutPriceChanged, "商品價格、運費或寄送方式已變動，請重新確認結帳內容。", "Item prices, shipping fees, or shipping options have changed. Please review your checkout again."},
		{apperr.ReasonCheckoutCalendarNotCovered, "目前無法計算出貨工作日期限，暫時無法結帳，請稍後再試。", "Unable to calculate the business-day shipping deadline right now. Please try again later."},
		{apperr.ReasonCheckoutVoucherUnavailable, "這張優惠券目前無法用於這筆結帳，請重新選擇。", "This coupon cannot be used for this checkout right now. Please choose another."},
		{apperr.ReasonRfqBuyerInactive, "您的帳號目前無法下單。", "Your account cannot place orders right now."},
		{apperr.ReasonRfqStoreNotOpen, "這家店目前沒有營業，無法接受報價。", "This store is not open right now, so the quote cannot be accepted."},
	} {
		err := apperr.DeveloperOnly(apperr.KindFailedPrecondition, "developer message").WithReason(tc.reason)
		zh := ConnectError(uitext.WithLocale(context.Background(), uitext.ZhTW), err)
		en := ConnectError(uitext.WithLocale(context.Background(), uitext.EN), err)
		if _, text := localizedOf(t, zh); text != tc.zh {
			t.Errorf("%s zh-TW = %q", tc.reason, text)
		}
		if _, text := localizedOf(t, en); text != tc.en {
			t.Errorf("%s en = %q", tc.reason, text)
		}
	}
}
