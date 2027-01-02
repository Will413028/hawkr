package model

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func TestCapabilitiesAreTheClosedFourteen(t *testing.T) {
	defaults := []Capability{
		"STOREFRONT_READ", "STOREFRONT_WRITE", "PRODUCTS_READ", "PRODUCTS_WRITE", "PRODUCTS_PUBLISH",
		"POSTS_READ", "POSTS_WRITE", "POSTS_PUBLISH", "ORDERS_READ", "MEDIA_UPLOAD",
	}
	all := slices.Insert(slices.Clone(defaults), 5, "PRODUCTS_DELETE")
	all = slices.Insert(all, 9, "POSTS_DELETE")
	all = slices.Insert(all, 11, "ORDERS_FULFILL", "ORDERS_REFUND")
	if got := Capabilities(); !slices.Equal(got, all) {
		t.Fatalf("Capabilities() = %v", got)
	}
	if got := DefaultCapabilities(); !slices.Equal(got, defaults) {
		t.Fatalf("DefaultCapabilities() = %v", got)
	}
	if !CapabilityProductsDelete.Valid() {
		t.Error("products.delete 應是可授權的能力")
	}
	if !CapabilityPostsDelete.Valid() {
		t.Error("posts.delete 應是可授權的能力")
	}
	if !CapabilityOrdersFulfill.Valid() || CapabilityOrdersFulfill.RiskLevel() != RiskHigh || !slices.Equal(CapabilityOrdersFulfill.DependsOn(), []Capability{CapabilityOrdersRead}) {
		t.Error("ORDERS_FULFILL is a high-risk capability that depends on ORDERS_READ")
	}
	if !CapabilityOrdersRefund.Valid() || CapabilityOrdersRefund.RiskLevel() != RiskHigh || !slices.Equal(CapabilityOrdersRefund.DependsOn(), []Capability{CapabilityOrdersRead}) {
		t.Error("ORDERS_REFUND is a high-risk capability that depends on ORDERS_READ")
	}
	for _, c := range []Capability{"STOREFRONT.READ", "ORDERS_WRITE", "payments.read", ""} {
		if c.Valid() {
			t.Errorf("%q 不在封閉的十四個值內", c)
		}
	}
}

func TestAuditActionRules(t *testing.T) {
	if n := len(AuditActions()); n != 26 {
		t.Fatalf("登錄的動作 %d 個，預期 26", n)
	}
	cases := []struct {
		action AuditAction
		risk   RiskLevel
		label  string
	}{
		{AuditProductUpdate, RiskMedium, "編輯商品"},
		{AuditProductPublish, RiskMedium, "上架商品"},
		{AuditProductDelete, RiskHigh, "刪除商品"},
		{AuditPostDelete, RiskHigh, "刪除貼文"},
		{AuditPostScheduleCancel, RiskMedium, "取消貼文排程"},
		{AuditProductStockAdjust, RiskMedium, "調整庫存"},
		{AuditProductStockSet, RiskMedium, "設定庫存"},
		{AuditProductDraft, RiskMedium, "商品轉為草稿"},
		{AuditOrderPIIReveal, RiskHigh, "查看訂單完整收件資訊"},
		{AuditOrderRead, RiskLow, "查看訂單"},
		{AuditOrderShip, RiskHigh, "出貨訂單"},
		{AuditOrderCancel, RiskHigh, "取消訂單"},
		{AuditOrderRefund, RiskHigh, "訂單退款"},
		{"ORDER_REFUND_APPROVE", RiskHigh, "ORDER_REFUND_APPROVE"},
	}
	for _, c := range cases {
		if c.action.RiskLevel() != c.risk || c.action.Label() != c.label {
			t.Errorf("%s = %s、%q，預期 %s、%q", c.action, c.action.RiskLevel(), c.action.Label(), c.risk, c.label)
		}
	}
	for _, a := range AuditActions() {
		if !a.Known() || a.Label() == string(a) {
			t.Errorf("%s 沒有標籤", a)
		}
	}
}

func TestReasons(t *testing.T) {
	opts := DelegationReasonOptions()
	if len(opts) != 3 || opts[0].Code != ReasonSellerRequest || opts[0].Label != "賣家請求（管理員記錄）" {
		t.Fatalf("選項 = %+v", opts)
	}
	for _, o := range opts {
		if o.Code.Label() != o.Label {
			t.Errorf("%+v", o)
		}
	}
	if r := DelegationReason("seller_request"); r.Label() != "" {
		t.Fatal("不認得的理由")
	}
}

func TestValidateCaseReference(t *testing.T) {
	ok := []string{"HK-1", "案件 2026-0927", strings.Repeat("1", 200)}
	bad := []string{"", " HK-1", "HK-1 ", "HK1", "沒有數字的編號", strings.Repeat("1", 201), "HK-1\nX"}
	for _, r := range ok {
		if err := ValidateCaseReference(r); err != nil {
			t.Errorf("%v：%v", r, err)
		}
	}
	for _, r := range bad {
		if d, ok := DelegationDenialOf(ValidateCaseReference(r)); !ok || d.Denial != DenialInvalidCommand {
			t.Errorf("%v 應該是 9260", r)
		}
	}
}

func TestPagingIsValidatedNotClamped(t *testing.T) {
	p, err := DelegationPaging[ids.DelegationSessionID]{}.Normalize()
	if err != nil || p.PageSize != 20 || p.Limit() != 21 {
		t.Fatalf("預設 = %+v, %v", p, err)
	}
	for _, bad := range []DelegationPaging[ids.DelegationSessionID]{{PageSize: 51}, {PageSize: -1}} {
		if _, err := bad.Normalize(); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%+v 應該是 9260", bad)
		}
	}
}

func TestEveryDenialIsClassified(t *testing.T) {
	for d := DenialInvalidCommand; d <= DenialAdminNotAllowlisted; d++ {
		err := DenyDeveloper(d, "x")
		if apperr.KindOf(err) == apperr.KindInternal {
			t.Errorf("拒絕 %d 沒有分類", d)
		}
		if got, ok := DelegationDenialOf(err); !ok || got.Denial != d || !strings.HasSuffix(got.Error(), ": x") {
			t.Errorf("DelegationDenialOf(%d) = %+v", d, got)
		}
	}
}

func TestMediaUploadAuditIsDenialOnly(t *testing.T) {
	if !AuditMediaUpload.Known() || !AuditMediaUpload.DenialOnly() || AuditMediaUpload.IsRead() || AuditMediaUpload.RiskLevel() != RiskLow {
		t.Fatalf("MEDIA_UPLOAD 規則不符：known=%v denial=%v isRead=%v risk=%v", AuditMediaUpload.Known(), AuditMediaUpload.DenialOnly(), AuditMediaUpload.IsRead(), AuditMediaUpload.RiskLevel())
	}
	if !ResourceMedia.Valid() || !CapabilityMediaUpload.Valid() {
		t.Fatal("MEDIA 資源與 media.upload 能力必須在封閉集合內")
	}
}

func TestEveryAuditActionIsClassifiedAsReadOrNot(t *testing.T) {
	read := map[AuditAction]bool{
		AuditStorefrontUpdate: false, AuditProductCreate: false, AuditProductUpdate: false, AuditProductPublish: false,
		AuditProductUnpublish: false, AuditProductBatchUnpublish: false, AuditProductDelete: false, AuditProductStockAdjust: false,
		AuditProductStockSet: false, AuditProductDraft: false, AuditPostCreate: false, AuditPostUpdate: false, AuditPostPublish: false,
		AuditPostUnpublish: false, AuditPostSchedule: false, AuditPostScheduleCancel: false, AuditPostDelete: false,
		AuditOrderPIIReveal: false, AuditOrderShip: false, AuditOrderCancel: false, AuditOrderRefund: false, AuditMediaUpload: false,
		AuditStorefrontRead: true, AuditProductRead: true, AuditPostRead: true, AuditOrderRead: true,
	}
	listed := ReadAuditActions()
	for _, a := range AuditActions() {
		want, ok := read[a]
		if !ok {
			t.Errorf("%s 沒有分類：新增動作時要決定它是不是讀取", a)
			continue
		}
		if a.IsRead() != want || slices.Contains(listed, string(a)) != want {
			t.Errorf("%s：IsRead=%v、在查詢清單=%v，預期 %v", a, a.IsRead(), slices.Contains(listed, string(a)), want)
		}
	}
	if len(read) != len(AuditActions()) {
		t.Errorf("分類表 %d 項、動作 %d 個", len(read), len(AuditActions()))
	}
}

func TestSessionDenialAnswersInTheRequestLocale(t *testing.T) {
	err := CheckSession(uitext.WithLocale(t.Context(), uitext.EN), DelegationSession{Status: DelegationRevoked}, CapabilityPostsRead)
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("err = %v", err)
	}
	message, ok := ae.UserSentence()
	sentence, locale := message.String(), message.Lang()
	if !ok || locale != uitext.EN || strings.ContainsFunc(sentence, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
		t.Fatalf("sentence = %q %q %v", sentence, locale, ok)
	}
}
