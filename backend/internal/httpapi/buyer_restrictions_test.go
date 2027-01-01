package httpapi

import (
	"context"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	modcatalog "github.com/Will413028/hawkr/backend/internal/modules/catalog"
	modmoderation "github.com/Will413028/hawkr/backend/internal/modules/moderation"
	modsocial "github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type recordingRestrictions struct{ accounts []uuid.UUID }

func (r *recordingRestrictions) RequireAccountUnrestricted(_ context.Context, accountID uuid.UUID) error {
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
	return withSession(suspendedAuth{}, mux)
}

func TestOnlyBlockedProceduresLookUpTheBuyerRestriction(t *testing.T) {
	restrictions := &recordingRestrictions{}
	h := restrictionMux(restrictionServices(t, restrictions))
	for procedure := range customerProcedures {
		restrictions.accounts = nil
		rec := callRestricted(t, h, "good", procedure)
		if slices.Contains(procedureNamesBlockedForARestrictedBuyer, procedure) {
			code, reason := reasonOf(t, rec.Body.Bytes())
			if rec.Code != http.StatusForbidden || code != "permission_denied" || reason != "BUYER_RESTRICTED" || !slices.Equal(restrictions.accounts, []uuid.UUID{idfixture.Account(9)}) {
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
	for procedure, p := range customerProcedures {
		if p.restriction == restrictedBuyerCheckedByModule {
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
	const write = "/hawkr.ordering.v1alpha1.OrderingAppService/ConfirmCheckout"
	for name, c := range map[string]struct {
		procedure string
		rule      buyerRestrictionRule
		want      string
	}{
		"漏標":    {write, 0, write + " 沒有買家限制宣告"},
		"讀取被標":  {procGetProfile, restrictedBuyerAllowed, procGetProfile + " 不是 App 的寫入"},
		"不合法的值": {write, 99, write + " 的買家限制宣告 99 不合法"},
	} {
		table := maps.Clone(customerProcedures)
		p := table[c.procedure]
		p.restriction = c.rule
		table[c.procedure] = p
		if err := checkProcedureTable("t", table, sellerDeclarations(), descriptors); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s：%v", name, err)
		}
	}
}
