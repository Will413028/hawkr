package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	modcatalog "github.com/Will413028/hawkr/backend/internal/modules/catalog"
	modmoderation "github.com/Will413028/hawkr/backend/internal/modules/moderation"
	modsocial "github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

type recordingRestrictions struct{ accounts []int64 }

func (r *recordingRestrictions) RequireAccountUnrestricted(_ context.Context, accountID int64) error {
	r.accounts = append(r.accounts, accountID)
	return apperr.DeveloperOnly(apperr.KindPermissionDenied, "restricted").WithReason(apperr.ReasonBuyerRestricted)
}

var procedureNamesBlockedForARestrictedBuyer = []string{
	"/hawkr.cart.v1alpha1.CartAppService/AddCartItem",
	"/hawkr.cart.v1alpha1.CartAppService/SetShippingSelection",
	"/hawkr.cart.v1alpha1.CartAppService/UpdateCartItemQuantity",
	"/hawkr.review.v1alpha1.ReviewAppService/CreateReview",
}

var procedureNamesCheckedByTheOwningModule = []string{
	"/hawkr.buyer.v1alpha1.BuyerAppService/FollowStore",
	"/hawkr.chat.v1alpha1.ChatAppService/SendMessage",
	"/hawkr.chat.v1alpha1.ChatAppService/SendMessageToStore",
	"/hawkr.coupon.v1alpha1.CouponAppService/ClaimCoupon",
	"/hawkr.ordering.v1alpha1.OrderingAppService/ConfirmCheckout",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/AcceptSellerQuote",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/ExecuteRfqPublication",
	"/hawkr.seller.v1alpha1.SellerAppService/ApplyStore",
	"/hawkr.social.v1alpha1.SocialAppService/CreateComment",
	"/hawkr.social.v1alpha1.SocialAppService/CreateForumEntry",
	"/hawkr.social.v1alpha1.SocialAppService/LikeComment",
	"/hawkr.social.v1alpha1.SocialAppService/LikePost",
	"/hawkr.social.v1alpha1.SocialAppService/SharePost",
	"/hawkr.social.v1alpha1.SocialAppService/UpdateComment",
	"/hawkr.social.v1alpha1.SocialAppService/UpdateForumEntry",
}

func restrictionServices(t *testing.T, restrictions buyerRestrictions) []service {
	t.Helper()
	services, err := connectServices(Deps{Moderation: &modmoderation.Module{}, Social: &modsocial.Module{}, Catalog: &modcatalog.Module{}, ClosingOrders: struct{ httpseller.ClosingOrders }{}, Stats: characterize.Stats(t), WebOrigin: characterize.WebOrigin(t), Images: characterize.Images(t), Logger: slog.New(slog.DiscardHandler), restrictions: restrictions}, handlerOptions(slog.New(slog.DiscardHandler))...)
	if err != nil {
		t.Fatal(err)
	}
	return services
}

func callRestricted(t *testing.T, h http.Handler, token, procedure string) (rec *httptest.ResponseRecorder) {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, procedure, strings.NewReader("{}"))
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	r.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	defer func() { _ = recover() }()
	h.ServeHTTP(rec, r)
	return rec
}

func restrictionMux(services []service) http.Handler {
	mux := http.NewServeMux()
	for _, s := range services {
		mux.Handle(s.path, s.handler)
	}
	return withSession(suspendedAuth{}, slog.New(slog.DiscardHandler), mux)
}

func TestOnlyBlockedProceduresLookUpTheBuyerRestriction(t *testing.T) {
	restrictions := &recordingRestrictions{}
	h := restrictionMux(restrictionServices(t, restrictions))
	for procedure := range customerEffects {
		restrictions.accounts = nil
		rec := callRestricted(t, h, "good", procedure)
		if slices.Contains(procedureNamesBlockedForARestrictedBuyer, procedure) {
			code, reason := reasonOf(t, rec.Body.Bytes())
			if rec.Code != http.StatusForbidden || code != "permission_denied" || reason != "BUYER_RESTRICTED" || !slices.Equal(restrictions.accounts, []int64{9}) {
				t.Errorf("%s：%d %q %q 查了 %v，預期 BUYER_RESTRICTED", procedure, rec.Code, code, reason, restrictions.accounts)
			}
			continue
		}
		if len(restrictions.accounts) != 0 {
			t.Errorf("%s 不是入口要擋的，卻查了限制", procedure)
		}
	}
}

func TestAnonymousCallersAreNotLookedUp(t *testing.T) {
	restrictions := &recordingRestrictions{}
	h := restrictionMux(restrictionServices(t, restrictions))
	for _, procedure := range procedureNamesBlockedForARestrictedBuyer {
		if rec := callRestricted(t, h, "", procedure); strings.Contains(rec.Body.String(), "BUYER_RESTRICTED") {
			t.Errorf("%s：匿名呼叫不該回 BUYER_RESTRICTED：%s", procedure, rec.Body)
		}
	}
	if len(restrictions.accounts) != 0 {
		t.Fatalf("匿名呼叫查了限制：%v", restrictions.accounts)
	}
}

func TestProceduresCheckedByTheOwningModuleAreDeclared(t *testing.T) {
	var got []string
	for procedure, rule := range buyerRestrictionRules {
		if rule == restrictedBuyerCheckedByModule {
			got = append(got, procedure)
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, procedureNamesCheckedByTheOwningModule) {
		t.Fatalf("由模組檢查的宣告 = %v", got)
	}
}

func TestBuyerRestrictionTableMustCoverEveryAppWrite(t *testing.T) {
	descriptors, err := customerServiceDescriptors(restrictionServices(t, &recordingRestrictions{}))
	if err != nil {
		t.Fatal(err)
	}
	clone := func() map[string]buyerRestrictionRule {
		c := map[string]buyerRestrictionRule{}
		for k, v := range buyerRestrictionRules {
			c[k] = v
		}
		return c
	}
	check := func(table map[string]buyerRestrictionRule) error {
		return checkBuyerRestrictionTable("t", table, customerEffects, descriptors)
	}
	if err := check(clone()); err != nil {
		t.Fatal(err)
	}
	const write = "/hawkr.ordering.v1alpha1.OrderingAppService/ConfirmCheckout"
	missing := clone()
	delete(missing, write)
	if err := check(missing); err == nil || !strings.Contains(err.Error(), write+" 沒有買家限制宣告") {
		t.Fatalf("漏標：%v", err)
	}
	read := clone()
	read[procGetProfile] = restrictedBuyerAllowed
	if err := check(read); err == nil || !strings.Contains(err.Error(), procGetProfile+" 不是 App 的寫入") {
		t.Fatalf("讀取被標：%v", err)
	}
	unknown := clone()
	unknown["/hawkr.buyer.v1alpha1.BuyerAppService/NotAMethod"] = restrictedBuyerAllowed
	if err := check(unknown); err == nil || !strings.Contains(err.Error(), "NotAMethod 有買家限制宣告，但 service 沒有這個方法") {
		t.Fatalf("多一個宣告：%v", err)
	}
	invalid := clone()
	invalid[write] = 0
	if err := check(invalid); err == nil || !strings.Contains(err.Error(), write+" 的買家限制宣告") {
		t.Fatalf("不合法的值：%v", err)
	}
}
