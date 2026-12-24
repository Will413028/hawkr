package apperr

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func TestKindOfFollowsTheErrorChain(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want Kind
	}{
		{"未分類", errors.New("boom"), KindInternal},
		{"nil", nil, KindInternal},
		{"InvalidInput", InvalidInput("title 必填"), KindInvalidInput},
		{"包過一層的 NotFound", fmt.Errorf("讀取 banner：%w", NotFound("banner %d 不存在", 7)), KindNotFound},
		{"VersionConflict", VersionConflict("banner was modified"), KindVersionConflict},
		{"AlreadyExists", AlreadyExists("門檻已經存在"), KindAlreadyExists},
		{"FailedPrecondition", FailedPrecondition("已達上限"), KindFailedPrecondition},
		{"Unauthenticated", Unauthenticated("登入已失效"), KindUnauthenticated},
		{"PermissionDenied", PermissionDenied("帳號已停權"), KindPermissionDenied},
		{"Unavailable", Unavailable("此登入方式目前無法使用"), KindUnavailable},
		{"ResourceExhausted", ResourceExhausted(time.Minute, "請稍後再試"), KindResourceExhausted},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := KindOf(c.err); got != c.want {
				t.Fatalf("KindOf = %v，預期 %v", got, c.want)
			}
		})
	}
}

func TestMessageIsFormatted(t *testing.T) {
	e := NotFound("banner %d 不存在", 7)
	if e.Message != "banner 7 不存在" {
		t.Fatalf("Message = %q", e.Message)
	}
}

func TestInvalidInputOnUsesTheMessage(t *testing.T) {
	e := InvalidInputOn([]string{"PreviewImageToken", "PopupImageToken"}, "新增 banner 必須上傳預覽圖與彈窗圖")
	want := []FieldViolation{
		{Field: "PreviewImageToken", Message: e.Message},
		{Field: "PopupImageToken", Message: e.Message},
	}
	if len(e.FieldViolations()) != len(want) || e.FieldViolations()[0] != want[0] || e.FieldViolations()[1] != want[1] {
		t.Fatalf("Violations = %+v，預期 %+v", e.FieldViolations(), want)
	}
}

func TestInvalidInputFieldsKeepsPerFieldMessages(t *testing.T) {
	e := InvalidInputFields([]FieldViolation{{"A", "缺 A"}, {"B", "缺 B"}}, "申請資料不完整")
	if e.Kind() != KindInvalidInput {
		t.Fatalf("Kind = %v", e.Kind())
	}
	got := e.FieldViolations()
	if len(got) != 2 || got[0] != (FieldViolation{"A", "缺 A"}) || got[1] != (FieldViolation{"B", "缺 B"}) {
		t.Fatalf("FieldViolations = %+v", got)
	}
}

func TestReasonsListsEveryDeclaredReason(t *testing.T) {
	want := []Reason{ReasonVersionConflict, ReasonSellerSuspended, ReasonProspectMatchFound, ReasonProspectTaxIDHeld, ReasonAgreementOutdated, ReasonSellerRequirementMissing, ReasonStoreOpeningSuspended, ReasonStoreOpeningTerminated, ReasonAccountHasStore, ReasonAccountSuspended, ReasonIdentityAlreadyLinked, ReasonReauthenticationRequired, ReasonContactEmailRequired, ReasonContentTakedownActive, ReasonReviewAlreadyExists, ReasonOrderNotReviewable, ReasonReviewWindowExpired, ReasonReviewHidden, ReasonReviewReplyTakenDown, ReasonReviewItemHasNoProduct, ReasonSelfMessageNotAllowed, ReasonStoreClosed, ReasonChatBlocked, ReasonReceiverDeleted, ReasonCrmTagNameTaken, ReasonCrmStoreTagLimit, ReasonCrmCustomerTagLimit, ReasonReplayCursorExpired, ReasonReplayCursorAhead, ReasonRequirementNotReady, ReasonApprovalPending, ReasonApprovalAlreadyResolved, ReasonRunNotActive, ReasonRfqResponseExpired, ReasonRfqCheckoutAlreadyActive, ReasonAgentMonthlyQuotaExceeded, ReasonImageQuotaExceeded, ReasonImageSafetyBlocked, ReasonImageRecitationBlocked, ReasonImageNotProduced, ReasonProcurementRunInProgress, ReasonAssistantTurnInProgress, ReasonAssistantTurnFailed, ReasonCouponCampaignNotActive, ReasonCouponOutsideWindow, ReasonCouponNotEligible, ReasonCouponStoreSuspended, ReasonCouponIssueLimitReached, ReasonCouponQuotaExceeded, ReasonCouponStoreNotFound, ReasonCouponStoreNotPublic, ReasonRestockSKUInStock, ReasonProductNotPublished, ReasonProductNotPurchasable, ReasonShippingFeeNotConfigured, ReasonProductHasActiveMeasure, ReasonContentMatchReviewPending, ReasonInsufficientStock, ReasonCartLineLimitReached, ReasonCancelReasonRequired, ReasonQuoteOrderCancelBySellerOnly, ReasonRestockProductDiscontinued, ReasonIdempotencyKeyReused, ReasonRequestInProgress, ReasonRfqDeclinedBySeller, ReasonRfqRequesterDeleted, ReasonRfqResponseDeadlinePassed, ReasonOutOfStock, ReasonPaymentAmountTooSmall, ReasonDestinationNotServed, ReasonCheckoutPriceChanged, ReasonCheckoutCalendarNotCovered, ReasonCheckoutVoucherUnavailable, ReasonOrderStatusInvalid, ReasonRfqRequestChanged, ReasonRfqBuyerInactive, ReasonRfqStoreNotOpen, ReasonRfqRequestClosed, ReasonRfqDestinationMismatch, ReasonAfterSaleAlreadyOpen, ReasonAfterSaleNotAllowed, ReasonAfterSaleLimitReached, ReasonAfterSaleStatusInvalid, ReasonAfterSaleEvidenceLimit, ReasonAfterSaleEvidenceRequired, ReasonReturnRejectionNotAllowed, ReasonRefundAmountExceeded, ReasonRefundAmountTooLow, ReasonRefundShortReasonRequired, ReasonNotReceivedTooEarly, ReasonOrderPersonalDataCleared}
	for i, name := range []string{"VERSION_CONFLICT", "SELLER_SUSPENDED", "PROSPECT_MATCH_FOUND", "PROSPECT_TAX_ID_HELD", "AGREEMENT_OUTDATED", "SELLER_REQUIREMENT_MISSING", "STORE_OPENING_SUSPENDED", "STORE_OPENING_TERMINATED", "ACCOUNT_HAS_STORE", "ACCOUNT_SUSPENDED", "IDENTITY_ALREADY_LINKED", "REAUTHENTICATION_REQUIRED", "CONTACT_EMAIL_REQUIRED", "CONTENT_TAKEDOWN_ACTIVE", "REVIEW_ALREADY_EXISTS", "ORDER_NOT_REVIEWABLE", "REVIEW_WINDOW_EXPIRED", "REVIEW_HIDDEN", "REVIEW_REPLY_TAKEN_DOWN", "REVIEW_ITEM_HAS_NO_PRODUCT", "SELF_MESSAGE_NOT_ALLOWED", "STORE_CLOSED", "CHAT_BLOCKED", "RECEIVER_DELETED", "CRM_TAG_NAME_TAKEN", "CRM_STORE_TAG_LIMIT", "CRM_CUSTOMER_TAG_LIMIT", "REPLAY_CURSOR_EXPIRED", "REPLAY_CURSOR_AHEAD", "REQUIREMENT_NOT_READY", "APPROVAL_PENDING", "APPROVAL_ALREADY_RESOLVED", "RUN_NOT_ACTIVE", "RFQ_RESPONSE_EXPIRED", "RFQ_CHECKOUT_ALREADY_ACTIVE", "AGENT_MONTHLY_QUOTA_EXCEEDED", "IMAGE_QUOTA_EXCEEDED", "IMAGE_SAFETY_BLOCKED", "IMAGE_RECITATION_BLOCKED", "IMAGE_NOT_PRODUCED", "PROCUREMENT_RUN_IN_PROGRESS", "ASSISTANT_TURN_IN_PROGRESS", "ASSISTANT_TURN_FAILED", "COUPON_CAMPAIGN_NOT_ACTIVE", "COUPON_OUTSIDE_WINDOW", "COUPON_NOT_ELIGIBLE", "COUPON_STORE_SUSPENDED", "COUPON_ISSUE_LIMIT_REACHED", "COUPON_QUOTA_EXCEEDED", "COUPON_STORE_NOT_FOUND", "COUPON_STORE_NOT_PUBLIC", "RESTOCK_SKU_IN_STOCK", "PRODUCT_NOT_PUBLISHED", "PRODUCT_NOT_PURCHASABLE", "SHIPPING_FEE_NOT_CONFIGURED", "PRODUCT_HAS_ACTIVE_MEASURE", "CONTENT_MATCH_REVIEW_PENDING", "INSUFFICIENT_STOCK", "CART_LINE_LIMIT_REACHED", "CANCEL_REASON_REQUIRED", "QUOTE_ORDER_CANCEL_BY_SELLER_ONLY", "RESTOCK_PRODUCT_DISCONTINUED", "IDEMPOTENCY_KEY_REUSED", "REQUEST_IN_PROGRESS", "RFQ_DECLINED_BY_SELLER", "RFQ_REQUESTER_DELETED", "RFQ_RESPONSE_DEADLINE_PASSED", "OUT_OF_STOCK", "PAYMENT_AMOUNT_TOO_SMALL", "DESTINATION_NOT_SERVED", "CHECKOUT_PRICE_CHANGED", "CHECKOUT_CALENDAR_NOT_COVERED", "CHECKOUT_VOUCHER_UNAVAILABLE", "ORDER_STATUS_INVALID", "RFQ_REQUEST_CHANGED", "RFQ_BUYER_INACTIVE", "RFQ_STORE_NOT_OPEN", "RFQ_REQUEST_CLOSED", "RFQ_DESTINATION_MISMATCH", "AFTER_SALE_ALREADY_OPEN", "AFTER_SALE_NOT_ALLOWED", "AFTER_SALE_LIMIT_REACHED", "AFTER_SALE_STATUS_INVALID", "AFTER_SALE_EVIDENCE_LIMIT", "AFTER_SALE_EVIDENCE_REQUIRED", "RETURN_REJECTION_NOT_ALLOWED", "REFUND_AMOUNT_EXCEEDED", "REFUND_AMOUNT_TOO_LOW", "REFUND_SHORT_REASON_REQUIRED", "NOT_RECEIVED_TOO_EARLY", "ORDER_PERSONAL_DATA_CLEARED"} {
		if want[i].String() != name {
			t.Errorf("第 %d 個常數的值是 %q，預期 %q", i, want[i].String(), name)
		}
	}
	got := Reasons()
	byName := func(a, b Reason) int { return strings.Compare(a.String(), b.String()) }
	slices.SortFunc(got, byName)
	slices.SortFunc(want, byName)
	if !slices.Equal(got, want) || len(got) != 91 {
		t.Fatalf("Reasons() = %v", got)
	}
	if (VersionConflict("x").Reason) != ReasonVersionConflict || (NotFound("x").Reason != Reason{}) || (InvalidInput("x").Reason != Reason{}) || len(InvalidInput("x").Metadata) != 0 {
		t.Fatal("VersionConflict 要帶 ReasonVersionConflict，其他分類預設沒有業務原因")
	}
}

func TestWithMetadataAccumulatesKeys(t *testing.T) {
	e := FailedPrecondition("x").WithReason(ReasonProspectMatchFound)
	if e.Metadata != nil {
		t.Fatalf("沒有設定時 Metadata 應為 nil：%v", e.Metadata)
	}
	e = e.WithMetadata("a", "1").WithMetadata("b", "2")
	if len(e.Metadata) != 2 || e.Metadata["a"] != "1" || e.Metadata["b"] != "2" {
		t.Fatalf("Metadata = %v", e.Metadata)
	}
}

func TestWithCauseKeepsPublicClassification(t *testing.T) {
	cause := PermissionDenied("private detail")
	public := Unauthenticated("public message")
	err := WithCause(public, cause)
	var got *Error
	if !errors.As(err, &got) || got != public || KindOf(err) != KindUnauthenticated || !errors.Is(err, public) || errors.Is(err, cause) {
		t.Fatalf("classification: %v", err)
	}
	if !strings.Contains(err.Error(), "private detail") {
		t.Fatal("missing diagnostic cause")
	}
}

func TestFieldViolationsReturnsACopy(t *testing.T) {
	e := InvalidInputOn([]string{"A"}, "不合法")
	e.FieldViolations()[0].Field = "changed"
	if got := e.FieldViolations()[0].Field; got != "A" {
		t.Fatalf("Field = %q，內部欄位被改動", got)
	}
}

func TestLocaleFollowsTheUitextMessageArgument(t *testing.T) {
	en := uitext.Message{Text: "Too long", Locale: uitext.EN}
	for name, e := range map[string]*Error{
		"invalid input":      InvalidInput("%s", en),
		"invalid input on":   InvalidInputOn([]string{"A"}, "%s", en),
		"not found":          NotFound("%s", en),
		"permission denied":  PermissionDenied("%s", en),
		"resource exhausted": ResourceExhausted(time.Second, "%s", en),
		"version conflict":   VersionConflict("%s", en),
	} {
		if e.Locale() != uitext.EN || e.Message != "Too long" {
			t.Errorf("%s：locale = %q，message = %q", name, e.Locale(), e.Message)
		}
	}
	if l := NotFound("%s", "找不到").Locale(); l != uitext.ZhTW {
		t.Errorf("字面值的語系 = %q", l)
	}
}

func panicsWith(f func()) (panicked bool) {
	defer func() { panicked = recover() != nil }()
	f()
	return false
}

func TestReasonWithHanMessagePanicsInTestMode(t *testing.T) {
	han := "找不到"
	for name, f := range map[string]func(){
		"literal":        func() { _ = FailedPrecondition("商品已售完").WithReason(ReasonOutOfStock) },
		"format arg":     func() { _ = FailedPrecondition("%s", "商品已售完").WithReason(ReasonOutOfStock) },
		"variable":       func() { _ = FailedPrecondition(han).WithReason(ReasonOutOfStock) },
		"uitext message": func() { _ = FailedPrecondition("%s", uitext.Message{Text: han}).WithReason(ReasonOutOfStock) },
		"wrapped error":  func() { _ = NotFound("load: %v", errors.New(han)).WithReason(ReasonOutOfStock) },
		"constructor":    func() { _ = VersionConflict("版本不符") },
		"after metadata": func() { _ = FailedPrecondition(han).WithMetadata("a", "b").WithReason(ReasonOutOfStock) },
		"direct field": func() {
			e := FailedPrecondition("x")
			e.Reason = ReasonOutOfStock
			e.Message = han
			e.AssertDeveloperMessage()
		},
	} {
		if !panicsWith(f) {
			t.Errorf("%s：帶 reason 的中文訊息要 panic", name)
		}
	}
}

func TestReasonWithEnglishMessageDoesNotPanic(t *testing.T) {
	if panicsWith(func() { _ = FailedPrecondition("sold out: %s", "sku-1").WithReason(ReasonOutOfStock) }) {
		t.Error("ASCII 訊息不該 panic")
	}
}

func TestHanMessageWithoutReasonDoesNotPanic(t *testing.T) {
	if panicsWith(func() { NotFound("找不到商品").AssertDeveloperMessage() }) {
		t.Error("沒有 reason 的中文訊息不在守門範圍")
	}
}
