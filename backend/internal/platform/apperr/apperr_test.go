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
		{"VersionConflict", VersionConflict("banner 已被修改"), KindVersionConflict},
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
	want := []Reason{ReasonVersionConflict, ReasonSellerSuspended, ReasonProspectMatchFound, ReasonProspectTaxIDHeld, ReasonAgreementOutdated, ReasonSellerRequirementMissing, ReasonStoreOpeningSuspended, ReasonStoreOpeningTerminated, ReasonAccountHasStore, ReasonAccountSuspended, ReasonIdentityAlreadyLinked, ReasonReauthenticationRequired, ReasonContactEmailRequired, ReasonContentTakedownActive, ReasonReviewAlreadyExists, ReasonOrderNotReviewable, ReasonReviewWindowExpired, ReasonReviewNotReplyable, ReasonSelfMessageNotAllowed, ReasonStoreClosed, ReasonChatBlocked, ReasonReceiverDeleted, ReasonCrmTagNameTaken, ReasonCrmTagLimit, ReasonReplayCursorExpired, ReasonReplayCursorAhead, ReasonRequirementNotReady, ReasonApprovalPending, ReasonApprovalAlreadyResolved, ReasonRunNotActive, ReasonRfqResponseExpired, ReasonRfqRecipientClosed, ReasonRfqCheckoutAlreadyActive, ReasonAgentMonthlyQuotaExceeded, ReasonImageQuotaExceeded, ReasonImageSafetyBlocked, ReasonImageRecitationBlocked, ReasonImageNotProduced, ReasonProcurementRunInProgress, ReasonAssistantTurnInProgress, ReasonAssistantTurnFailed, ReasonCouponCampaignNotActive, ReasonCouponOutsideWindow, ReasonCouponNotEligible, ReasonCouponStoreSuspended, ReasonCouponIssueLimitReached, ReasonCouponQuotaExceeded, ReasonCouponStoreNotFound, ReasonCouponStoreNotPublic, ReasonRestockSKUInStock, ReasonProductNotPublished, ReasonProductNotPurchasable, ReasonShippingFeeNotConfigured, ReasonProductHasActiveMeasure, ReasonContentMatchReviewPending, ReasonInsufficientStock, ReasonCartLineLimitReached, ReasonRestockProductDiscontinued, ReasonIdempotencyKeyReused, ReasonRequestInProgress}
	if got := Reasons(); !slices.Equal(got, want) || len(got) != 60 || got[0].String() != "VERSION_CONFLICT" || got[1].String() != "SELLER_SUSPENDED" || got[2].String() != "PROSPECT_MATCH_FOUND" || got[3].String() != "PROSPECT_TAX_ID_HELD" || got[4].String() != "AGREEMENT_OUTDATED" || got[5].String() != "SELLER_REQUIREMENT_MISSING" || got[6].String() != "STORE_OPENING_SUSPENDED" || got[7].String() != "STORE_OPENING_TERMINATED" || got[8].String() != "ACCOUNT_HAS_STORE" || got[9].String() != "ACCOUNT_SUSPENDED" || got[10].String() != "IDENTITY_ALREADY_LINKED" || got[11].String() != "REAUTHENTICATION_REQUIRED" || got[12].String() != "CONTACT_EMAIL_REQUIRED" || got[13].String() != "CONTENT_TAKEDOWN_ACTIVE" || got[14].String() != "REVIEW_ALREADY_EXISTS" || got[15].String() != "ORDER_NOT_REVIEWABLE" || got[16].String() != "REVIEW_WINDOW_EXPIRED" || got[17].String() != "REVIEW_NOT_REPLYABLE" || got[18].String() != "SELF_MESSAGE_NOT_ALLOWED" || got[19].String() != "STORE_CLOSED" || got[20].String() != "CHAT_BLOCKED" || got[21].String() != "RECEIVER_DELETED" || got[22].String() != "CRM_TAG_NAME_TAKEN" || got[23].String() != "CRM_TAG_LIMIT" || got[24].String() != "REPLAY_CURSOR_EXPIRED" || got[25].String() != "REPLAY_CURSOR_AHEAD" || got[26].String() != "REQUIREMENT_NOT_READY" || got[27].String() != "APPROVAL_PENDING" || got[28].String() != "APPROVAL_ALREADY_RESOLVED" || got[29].String() != "RUN_NOT_ACTIVE" || got[30].String() != "RFQ_RESPONSE_EXPIRED" || got[31].String() != "RFQ_RECIPIENT_CLOSED" || got[32].String() != "RFQ_CHECKOUT_ALREADY_ACTIVE" || got[33].String() != "AGENT_MONTHLY_QUOTA_EXCEEDED" || got[34].String() != "IMAGE_QUOTA_EXCEEDED" || got[35].String() != "IMAGE_SAFETY_BLOCKED" || got[36].String() != "IMAGE_RECITATION_BLOCKED" || got[37].String() != "IMAGE_NOT_PRODUCED" || got[38].String() != "PROCUREMENT_RUN_IN_PROGRESS" || got[39].String() != "ASSISTANT_TURN_IN_PROGRESS" || got[40].String() != "ASSISTANT_TURN_FAILED" || got[41].String() != "COUPON_CAMPAIGN_NOT_ACTIVE" || got[46].String() != "COUPON_QUOTA_EXCEEDED" || got[47].String() != "COUPON_STORE_NOT_FOUND" || got[48].String() != "COUPON_STORE_NOT_PUBLIC" || got[49].String() != "RESTOCK_SKU_IN_STOCK" || got[50].String() != "PRODUCT_NOT_PUBLISHED" || got[51].String() != "PRODUCT_NOT_PURCHASABLE" || got[52].String() != "SHIPPING_FEE_NOT_CONFIGURED" || got[53].String() != "PRODUCT_HAS_ACTIVE_MEASURE" || got[54].String() != "CONTENT_MATCH_REVIEW_PENDING" || got[55].String() != "INSUFFICIENT_STOCK" || got[56].String() != "CART_LINE_LIMIT_REACHED" || got[57].String() != "RESTOCK_PRODUCT_DISCONTINUED" || got[58].String() != "IDEMPOTENCY_KEY_REUSED" || got[59].String() != "REQUEST_IN_PROGRESS" {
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
