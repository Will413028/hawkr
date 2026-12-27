package apperr

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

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
		{"InvalidInput", DeveloperOnly(KindInvalidInput, "x"), KindInvalidInput},
		{"VersionConflict", DeveloperOnly(KindVersionConflict, "x"), KindVersionConflict},
		{"AlreadyExists", DeveloperOnly(KindAlreadyExists, "x"), KindAlreadyExists},
		{"FailedPrecondition", DeveloperOnly(KindFailedPrecondition, "x"), KindFailedPrecondition},
		{"Unauthenticated", DeveloperOnly(KindUnauthenticated, "x"), KindUnauthenticated},
		{"PermissionDenied", DeveloperOnly(KindPermissionDenied, "x"), KindPermissionDenied},
		{"Unavailable", DeveloperOnly(KindUnavailable, "x"), KindUnavailable},
		{"ResourceExhausted", DeveloperOnly(KindResourceExhausted, "x"), KindResourceExhausted},
		{"包過一層的 NotFound", fmt.Errorf("讀取 banner：%w", DeveloperOnly(KindNotFound, "x")), KindNotFound},
		{"使用者句", ForUser(KindNotFound, uitext.TestMessage(uitext.ZhTW, "找不到")), KindNotFound},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := KindOf(c.err); got != c.want {
				t.Fatalf("KindOf = %v，預期 %v", got, c.want)
			}
		})
	}
}

func TestOnUsesTheMessage(t *testing.T) {
	e := ForUser(KindInvalidInput, uitext.TestMessage(uitext.ZhTW, "新增 banner 必須上傳預覽圖與彈窗圖")).On("PreviewImageToken", "PopupImageToken")
	got := e.FieldViolations()
	if len(got) != 2 || got[0].Field != "PreviewImageToken" || got[1].Field != "PopupImageToken" {
		t.Fatalf("Violations = %+v", got)
	}
	want, _ := e.UserSentence()
	for _, v := range got {
		if sentence, ok := v.Sentence(); !ok || sentence != want || v.DeveloperMessage() != e.DeveloperMessage() {
			t.Fatalf("Violations = %+v", got)
		}
	}
}

func TestWithViolationsKeepsPerFieldMessages(t *testing.T) {
	e := ForUser(KindInvalidInput, uitext.TestMessage(uitext.ZhTW, "申請資料不完整")).WithViolations(
		UserViolation("A", uitext.TestMessage(uitext.ZhTW, "缺 A")), UserViolation("B", uitext.TestMessage(uitext.ZhTW, "缺 B")))
	if e.Kind() != KindInvalidInput {
		t.Fatalf("Kind = %v", e.Kind())
	}
	got := e.FieldViolations()
	if len(got) != 2 || got[0].Field != "A" || got[1].Field != "B" {
		t.Fatalf("FieldViolations = %+v", got)
	}
	for i, want := range []string{"缺 A", "缺 B"} {
		if sentence, ok := got[i].Sentence(); !ok || sentence.String() != want {
			t.Fatalf("FieldViolations = %+v", got)
		}
	}
}

func TestReasonsListsEveryDeclaredReason(t *testing.T) {
	want := []Reason{ReasonVersionConflict, ReasonSellerSuspended, ReasonProspectMatchFound, ReasonProspectTaxIDHeld, ReasonAgreementOutdated, ReasonSellerRequirementMissing, ReasonStoreOpeningSuspended, ReasonStoreOpeningTerminated, ReasonAccountHasStore, ReasonAccountSuspended, ReasonBuyerRestricted, ReasonIdentityAlreadyLinked, ReasonReauthenticationRequired, ReasonContactEmailRequired, ReasonContentTakedownActive, ReasonReviewAlreadyExists, ReasonOrderNotReviewable, ReasonReviewWindowExpired, ReasonReviewHidden, ReasonReviewReplyTakenDown, ReasonReviewItemHasNoProduct, ReasonSelfMessageNotAllowed, ReasonStoreClosed, ReasonChatBlocked, ReasonReceiverDeleted, ReasonCrmTagNameTaken, ReasonCrmStoreTagLimit, ReasonCrmCustomerTagLimit, ReasonReplayCursorExpired, ReasonReplayCursorAhead, ReasonRequirementNotReady, ReasonApprovalPending, ReasonApprovalAlreadyResolved, ReasonRunNotActive, ReasonRfqResponseExpired, ReasonRfqCheckoutAlreadyActive, ReasonAgentMonthlyQuotaExceeded, ReasonImageQuotaExceeded, ReasonImageSafetyBlocked, ReasonImageRecitationBlocked, ReasonImageNotProduced, ReasonProcurementRunInProgress, ReasonAssistantTurnInProgress, ReasonAssistantTurnFailed, ReasonCouponCampaignNotActive, ReasonCouponOutsideWindow, ReasonCouponNotEligible, ReasonCouponStoreSuspended, ReasonCouponIssueLimitReached, ReasonCouponQuotaExceeded, ReasonCouponStoreNotFound, ReasonCouponStoreNotPublic, ReasonRestockSKUInStock, ReasonProductNotPublished, ReasonProductNotPurchasable, ReasonShippingFeeNotConfigured, ReasonProductHasActiveMeasure, ReasonContentMatchReviewPending, ReasonInsufficientStock, ReasonCartLineLimitReached, ReasonCancelReasonRequired, ReasonQuoteOrderCancelBySellerOnly, ReasonRestockProductDiscontinued, ReasonIdempotencyKeyReused, ReasonRequestInProgress, ReasonRfqDeclinedBySeller, ReasonRfqRequesterDeleted, ReasonRfqResponseDeadlinePassed, ReasonOutOfStock, ReasonPaymentAmountTooSmall, ReasonDestinationNotServed, ReasonCheckoutPriceChanged, ReasonCheckoutCalendarNotCovered, ReasonCheckoutVoucherUnavailable, ReasonOrderStatusInvalid, ReasonRfqRequestChanged, ReasonRfqBuyerInactive, ReasonRfqStoreNotOpen, ReasonRfqRequestClosed, ReasonRfqDestinationMismatch, ReasonAfterSaleAlreadyOpen, ReasonAfterSaleNotAllowed, ReasonAfterSaleLimitReached, ReasonAfterSaleStatusInvalid, ReasonAfterSaleEvidenceLimit, ReasonAfterSaleEvidenceRequired, ReasonReturnRejectionNotAllowed, ReasonRefundAmountExceeded, ReasonRefundAmountTooLow, ReasonRefundShortReasonRequired, ReasonNotReceivedTooEarly, ReasonOrderPersonalDataCleared}
	for i, name := range []string{"VERSION_CONFLICT", "SELLER_SUSPENDED", "PROSPECT_MATCH_FOUND", "PROSPECT_TAX_ID_HELD", "AGREEMENT_OUTDATED", "SELLER_REQUIREMENT_MISSING", "STORE_OPENING_SUSPENDED", "STORE_OPENING_TERMINATED", "ACCOUNT_HAS_STORE", "ACCOUNT_SUSPENDED", "BUYER_RESTRICTED", "IDENTITY_ALREADY_LINKED", "REAUTHENTICATION_REQUIRED", "CONTACT_EMAIL_REQUIRED", "CONTENT_TAKEDOWN_ACTIVE", "REVIEW_ALREADY_EXISTS", "ORDER_NOT_REVIEWABLE", "REVIEW_WINDOW_EXPIRED", "REVIEW_HIDDEN", "REVIEW_REPLY_TAKEN_DOWN", "REVIEW_ITEM_HAS_NO_PRODUCT", "SELF_MESSAGE_NOT_ALLOWED", "STORE_CLOSED", "CHAT_BLOCKED", "RECEIVER_DELETED", "CRM_TAG_NAME_TAKEN", "CRM_STORE_TAG_LIMIT", "CRM_CUSTOMER_TAG_LIMIT", "REPLAY_CURSOR_EXPIRED", "REPLAY_CURSOR_AHEAD", "REQUIREMENT_NOT_READY", "APPROVAL_PENDING", "APPROVAL_ALREADY_RESOLVED", "RUN_NOT_ACTIVE", "RFQ_RESPONSE_EXPIRED", "RFQ_CHECKOUT_ALREADY_ACTIVE", "AGENT_MONTHLY_QUOTA_EXCEEDED", "IMAGE_QUOTA_EXCEEDED", "IMAGE_SAFETY_BLOCKED", "IMAGE_RECITATION_BLOCKED", "IMAGE_NOT_PRODUCED", "PROCUREMENT_RUN_IN_PROGRESS", "ASSISTANT_TURN_IN_PROGRESS", "ASSISTANT_TURN_FAILED", "COUPON_CAMPAIGN_NOT_ACTIVE", "COUPON_OUTSIDE_WINDOW", "COUPON_NOT_ELIGIBLE", "COUPON_STORE_SUSPENDED", "COUPON_ISSUE_LIMIT_REACHED", "COUPON_QUOTA_EXCEEDED", "COUPON_STORE_NOT_FOUND", "COUPON_STORE_NOT_PUBLIC", "RESTOCK_SKU_IN_STOCK", "PRODUCT_NOT_PUBLISHED", "PRODUCT_NOT_PURCHASABLE", "SHIPPING_FEE_NOT_CONFIGURED", "PRODUCT_HAS_ACTIVE_MEASURE", "CONTENT_MATCH_REVIEW_PENDING", "INSUFFICIENT_STOCK", "CART_LINE_LIMIT_REACHED", "CANCEL_REASON_REQUIRED", "QUOTE_ORDER_CANCEL_BY_SELLER_ONLY", "RESTOCK_PRODUCT_DISCONTINUED", "IDEMPOTENCY_KEY_REUSED", "REQUEST_IN_PROGRESS", "RFQ_DECLINED_BY_SELLER", "RFQ_REQUESTER_DELETED", "RFQ_RESPONSE_DEADLINE_PASSED", "OUT_OF_STOCK", "PAYMENT_AMOUNT_TOO_SMALL", "DESTINATION_NOT_SERVED", "CHECKOUT_PRICE_CHANGED", "CHECKOUT_CALENDAR_NOT_COVERED", "CHECKOUT_VOUCHER_UNAVAILABLE", "ORDER_STATUS_INVALID", "RFQ_REQUEST_CHANGED", "RFQ_BUYER_INACTIVE", "RFQ_STORE_NOT_OPEN", "RFQ_REQUEST_CLOSED", "RFQ_DESTINATION_MISMATCH", "AFTER_SALE_ALREADY_OPEN", "AFTER_SALE_NOT_ALLOWED", "AFTER_SALE_LIMIT_REACHED", "AFTER_SALE_STATUS_INVALID", "AFTER_SALE_EVIDENCE_LIMIT", "AFTER_SALE_EVIDENCE_REQUIRED", "RETURN_REJECTION_NOT_ALLOWED", "REFUND_AMOUNT_EXCEEDED", "REFUND_AMOUNT_TOO_LOW", "REFUND_SHORT_REASON_REQUIRED", "NOT_RECEIVED_TOO_EARLY", "ORDER_PERSONAL_DATA_CLEARED"} {
		if want[i].String() != name {
			t.Errorf("第 %d 個常數的值是 %q，預期 %q", i, want[i].String(), name)
		}
	}
	got := Reasons()
	byName := func(a, b Reason) int { return strings.Compare(a.String(), b.String()) }
	slices.SortFunc(got, byName)
	slices.SortFunc(want, byName)
	if !slices.Equal(got, want) || len(got) != 92 {
		t.Fatalf("Reasons() = %v", got)
	}
	sentence := uitext.TestMessage(uitext.ZhTW, "版本不符")
	for _, e := range []*Error{DeveloperOnly(KindVersionConflict, "x"), ForUser(KindVersionConflict, sentence)} {
		if e.Reason != ReasonVersionConflict {
			t.Fatalf("VersionConflict 要帶 ReasonVersionConflict：%v", e.Reason)
		}
	}
	for _, e := range []*Error{DeveloperOnly(KindNotFound, "x"), ForUser(KindInvalidInput, sentence)} {
		if (e.Reason != Reason{}) || len(e.Metadata) != 0 {
			t.Fatalf("其他分類預設沒有業務原因：%v %v", e.Reason, e.Metadata)
		}
	}
}

func TestWithMetadataAccumulatesKeys(t *testing.T) {
	e := DeveloperOnly(KindFailedPrecondition, "x").WithReason(ReasonProspectMatchFound)
	if e.Metadata != nil {
		t.Fatalf("沒有設定時 Metadata 應為 nil：%v", e.Metadata)
	}
	e = e.WithMetadata("a", "1").WithMetadata("b", "2")
	if len(e.Metadata) != 2 || e.Metadata["a"] != "1" || e.Metadata["b"] != "2" {
		t.Fatalf("Metadata = %v", e.Metadata)
	}
}

func TestWithCauseKeepsPublicClassification(t *testing.T) {
	cause := DeveloperOnly(KindPermissionDenied, "private detail")
	public := DeveloperOnly(KindUnauthenticated, "public message")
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
	e := DeveloperOnly(KindInvalidInput, "invalid").On("A")
	e.FieldViolations()[0].Field = "changed"
	if got := e.FieldViolations()[0].Field; got != "A" {
		t.Fatalf("Field = %q，內部欄位被改動", got)
	}
}

func TestLocaleFollowsTheUserSentence(t *testing.T) {
	en := uitext.TestMessage(uitext.EN, "Too long")
	for _, kind := range []Kind{KindInvalidInput, KindNotFound, KindPermissionDenied, KindResourceExhausted, KindVersionConflict} {
		e := ForUser(kind, en)
		if sentence, ok := e.UserSentence(); !ok || sentence != en {
			t.Errorf("%v：使用者句 = %q（%q）", kind, sentence, sentence.Lang())
		}
		if e.DeveloperMessage() != en.Key() || e.Error() != e.Kind().String()+": "+en.Key() {
			t.Errorf("%v：開發者訊息 = %q、%q，要代號 %q", kind, e.DeveloperMessage(), e.Error(), en.Key())
		}
	}
	if sentence, ok := DeveloperOnly(KindNotFound, "not found").UserSentence(); ok {
		t.Errorf("開發者訊息不是使用者句：%q", sentence)
	}
}

func panicsWith(f func()) (panicked bool) {
	defer func() { panicked = recover() != nil }()
	f()
	return false
}

func TestReasonWithHanMessagePanicsInTestMode(t *testing.T) {
	han := "找不到"
	developer := func(message string) *Error { return DeveloperOnly(KindFailedPrecondition, message) }
	for name, f := range map[string]func(){
		"literal":        func() { _ = developer("商品已售完").WithReason(ReasonOutOfStock) },
		"variable":       func() { _ = developer(han).WithReason(ReasonOutOfStock) },
		"uitext message": func() { _ = developer(uitext.TestMessage(uitext.ZhTW, han).String()).WithReason(ReasonOutOfStock) },
		"wrapped error":  func() { _ = developer(fmt.Sprintf("load: %v", errors.New(han))).WithReason(ReasonOutOfStock) },
		"constructor":    func() { _ = DeveloperOnly(KindVersionConflict, "版本不符") },
		"after metadata": func() { _ = developer(han).WithMetadata("a", "b").WithReason(ReasonOutOfStock) },
		"direct field": func() {
			e := developer("x")
			e.Reason = ReasonOutOfStock
			e.developer = han
			e.AssertDeveloperMessage()
		},
	} {
		if !panicsWith(f) {
			t.Errorf("%s：帶 reason 的中文訊息要 panic", name)
		}
	}
}

func TestReasonWithEnglishMessageDoesNotPanic(t *testing.T) {
	if panicsWith(func() {
		_ = DeveloperOnly(KindFailedPrecondition, "sold out: sku-1").WithReason(ReasonOutOfStock)
		_ = ForUser(KindFailedPrecondition, uitext.TestMessage(uitext.ZhTW, "已售完")).WithReason(ReasonOutOfStock)
	}) {
		t.Error("英文開發者訊息與使用者句都不該 panic")
	}
}

func TestHanMessageWithoutReasonDoesNotPanic(t *testing.T) {
	if panicsWith(func() { DeveloperOnly(KindNotFound, "找不到商品").AssertDeveloperMessage() }) {
		t.Error("沒有 reason 的中文訊息不在守門範圍")
	}
}
