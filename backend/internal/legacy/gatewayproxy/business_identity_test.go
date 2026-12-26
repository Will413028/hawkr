package gatewayproxy

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

type buyerLookupFunc func(context.Context, int64) (int64, error)

func (f buyerLookupFunc) CurrentBuyerID(ctx context.Context, id int64) (int64, error) {
	return f(ctx, id)
}

type sellerLookupFunc func(context.Context, int64) (seller.Store, error)

func (f sellerLookupFunc) CurrentStore(ctx context.Context, id int64) (seller.Store, error) {
	return f(ctx, id)
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func capabilityTokens(h http.Header) []string {
	v := h.Get(HeaderSellerCapabilities)
	if v == "" {
		return nil
	}
	return strings.Split(v, ",")
}

func tokensOf(caps []seller.Capability) []string {
	out := make([]string, len(caps))
	for i, c := range caps {
		out[i] = string(c)
	}
	return out
}

func TestSetIdentityBusinessHeaders(t *testing.T) {
	caps := []seller.Capability{seller.CapOrderFulfill, seller.CapNotification}
	for _, tc := range []struct {
		name                             string
		kind                             identity.PrincipalKind
		roles                            []identity.Role
		authenticated                    bool
		store                            int64
		wantBuyer, wantStore, wantReason string
		wantCaps                         []string
	}{
		{"訪客", identity.PrincipalAccount, nil, false, 82, "", "", "", nil},
		{"買家", identity.PrincipalAccount, nil, true, 82, "71", "", "", nil},
		{"賣家也是買家", identity.PrincipalAccount, []identity.Role{identity.RoleSeller}, true, 82, "71", "82", "9601", tokensOf(caps)},
		{"管理員", identity.PrincipalAdmin, []identity.Role{identity.RoleSeller}, true, 82, "", "", "", nil},
		{"沒有店家", identity.PrincipalAccount, []identity.Role{identity.RoleSeller}, true, 0, "71", "", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := http.Header{}
			for _, k := range []string{HeaderBuyerID, HeaderStoreID, HeaderSellerSuspended, HeaderSellerCapabilities} {
				h.Set(k, "FORGED")
			}
			c := Caller{Principal: identity.Principal{Kind: tc.kind, ID: 7, Roles: tc.roles}, BuyerID: 71, StoreID: tc.store, SellerSuspended: "9601", SellerCapabilities: caps}
			SetIdentity(h, c, tc.authenticated)
			for k, want := range map[string]string{HeaderBuyerID: tc.wantBuyer, HeaderStoreID: tc.wantStore, HeaderSellerSuspended: tc.wantReason} {
				if got := h.Get(k); got != want {
					t.Errorf("%s = %q, want %q", k, got, want)
				}
			}
			if got := capabilityTokens(h); !slices.Equal(got, tc.wantCaps) {
				t.Errorf("%s = %v, want %v", HeaderSellerCapabilities, got, tc.wantCaps)
			}
		})
	}
}

func riskMeasure(ground seller.RiskGround) seller.EffectiveRestriction {
	return seller.EffectiveRestriction{Kind: seller.RestrictionSuspended, SourceID: uuid.NewV7(), Basis: moderation.BasisRisk, RiskGround: &ground}
}

func violationMeasure() seller.EffectiveRestriction {
	return seller.EffectiveRestriction{Kind: seller.RestrictionSuspended, SourceID: uuid.NewV7(), Basis: moderation.BasisViolation}
}

func suspendedByRisk(ground seller.RiskGround) seller.Store {
	return storeIn(seller.Active, riskMeasure(ground))
}

func storeIn(status seller.Status, effective ...seller.EffectiveRestriction) seller.Store {
	var st seller.Store
	st.StoreID, st.Status, st.Sanctions = 82, status, seller.SanctionedBy(effective...)
	st.Conditions = seller.Conditions{
		Derived: true, Active: status != seller.Closed, NotClosing: status != seller.Closing, KYCApproved: true, TransfersActive: true,
		StoreName: true, Logo: true, Address: true,
	}
	return st
}

func TestForwardBusinessIdentity(t *testing.T) {
	seller2 := []identity.Role{identity.RoleSeller}
	for _, tc := range []struct {
		name                                        string
		roles                                       []identity.Role
		admin, guest                                bool
		store                                       seller.Store
		sellerErr                                   error
		buyerError, buyerMissing                    bool
		wantStatus, wantSellerCalls, wantBuyerCalls int
		wantReason                                  string
		logged                                      string
	}{
		{name: "買家", wantStatus: 200, wantBuyerCalls: 1},
		{name: "賣家也是買家", roles: seller2, store: storeIn(seller.Active), wantStatus: 200, wantSellerCalls: 1, wantBuyerCalls: 1},
		{name: "管理員", admin: true, roles: seller2, wantStatus: 200},
		{name: "訪客", guest: true, wantStatus: 200},
		{name: "風險停權（舊的管理員停權）", roles: seller2, store: suspendedByRisk(seller.RiskFraud), wantStatus: 200, wantSellerCalls: 1, wantBuyerCalls: 1, wantReason: "9603"},
		{name: "認定停權（舊的治理停權）", roles: seller2, store: storeIn(seller.Active, violationMeasure()), wantStatus: 200, wantSellerCalls: 1, wantBuyerCalls: 1, wantReason: "SUSPENDED_GOVERNANCE"},
		{name: "兩種停權並存：風險優先", roles: seller2, store: storeIn(seller.Active, violationMeasure(), riskMeasure(seller.RiskSecurity)), wantStatus: 200, wantSellerCalls: 1, wantBuyerCalls: 1, wantReason: "9603"},
		{name: "等待刪除", roles: seller2, store: storeIn(seller.Closing), wantStatus: 200, wantSellerCalls: 1, wantBuyerCalls: 1},
		{name: "沒有現任店家", roles: seller2, sellerErr: apperr.DeveloperOnly(apperr.KindNotFound, "no current store"), wantStatus: 500, wantSellerCalls: 1, wantBuyerCalls: 1, logged: "沒有現任店家"},
		{name: "賣家失敗", roles: seller2, sellerErr: errors.New("seller unavailable"), wantStatus: 503, wantSellerCalls: 1, wantBuyerCalls: 1},
		{name: "沒有推導過停權狀態", roles: seller2, store: seller.Store{StoreID: 82, Status: seller.Active}, wantStatus: 503, wantSellerCalls: 1, wantBuyerCalls: 1},
		{name: "不認得的風險類型", roles: seller2, store: suspendedByRisk("NOT_A_GROUND"), wantStatus: 503, wantSellerCalls: 1, wantBuyerCalls: 1},
		{name: "不認得的措施依據", roles: seller2, store: storeIn(seller.Active, seller.EffectiveRestriction{Kind: seller.RestrictionSuspended, Basis: "MYSTERY"}), wantStatus: 503, wantSellerCalls: 1, wantBuyerCalls: 1},
		{name: "現任店家沒有任何能力", roles: seller2, store: storeIn(seller.Closed), wantStatus: 503, wantSellerCalls: 1, wantBuyerCalls: 1},
		{name: "買家查詢失敗", buyerError: true, wantStatus: 503, wantBuyerCalls: 1},
		{name: "買家查詢失敗時不查店家", roles: seller2, buyerError: true, wantStatus: 503, wantBuyerCalls: 1},
		{name: "存活的帳號沒有買家", roles: seller2, buyerMissing: true, wantStatus: 500, wantBuyerCalls: 1, logged: "沒有現任買家"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sellerCalls, buyerCalls, upstreamCalls := 0, 0, 0
			kind := identity.PrincipalAccount
			if tc.admin {
				kind = identity.PrincipalAdmin
			}
			var logs strings.Builder
			h, err := New("http://gateway.invalid", func(context.Context) (Caller, bool) {
				return Caller{Principal: identity.Principal{Kind: kind, ID: 7, Roles: tc.roles}, BuyerID: 999}, !tc.guest
			}, buyerLookupFunc(func(_ context.Context, id int64) (int64, error) {
				buyerCalls++
				if id != 7 {
					t.Fatalf("account = %d", id)
				}
				if tc.buyerError {
					return 0, errors.New("buyer unavailable")
				}
				if tc.buyerMissing {
					return 0, apperr.DeveloperOnly(apperr.KindNotFound, "buyer profile not found")
				}
				return 71, nil
			}), sellerLookupFunc(func(_ context.Context, id int64) (seller.Store, error) {
				sellerCalls++
				if id != 7 {
					t.Fatalf("account = %d", id)
				}
				return tc.store, tc.sellerErr
			}), nil, slog.New(slog.NewTextHandler(&logs, nil)))
			if err != nil {
				t.Fatal(err)
			}
			h.(*forwarder).proxy.Transport = transportFunc(func(req *http.Request) (*http.Response, error) {
				upstreamCalls++
				wantBuyer, wantStore := "", ""
				var wantCaps []string
				if !tc.admin && !tc.guest {
					wantBuyer = "71"
					if slices.Contains(tc.roles, identity.RoleSeller) {
						wantStore, wantCaps = "82", tokensOf(seller.ActiveCapabilities(seller.CapabilitiesOf(tc.store)))
					}
				}
				for k, want := range map[string]string{HeaderBuyerID: wantBuyer, HeaderStoreID: wantStore, HeaderSellerSuspended: tc.wantReason} {
					if got := req.Header.Get(k); got != want {
						t.Errorf("%s = %q, want %q", k, got, want)
					}
				}
				if got := capabilityTokens(req.Header); !slices.Equal(got, wantCaps) || (wantStore != "" && len(got) == 0) {
					t.Errorf("%s = %v, want %v", HeaderSellerCapabilities, got, wantCaps)
				}
				return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("ok"))}, nil
			})
			req := httptest.NewRequestWithContext(t.Context(), "GET", "/api/v1/test", nil)
			for _, k := range []string{HeaderBuyerID, HeaderStoreID, HeaderSellerSuspended, HeaderSellerCapabilities} {
				req.Header.Set(k, "FORGED")
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != tc.wantStatus || sellerCalls != tc.wantSellerCalls || buyerCalls != tc.wantBuyerCalls {
				t.Fatalf("status=%d seller=%d buyer=%d", w.Code, sellerCalls, buyerCalls)
			}
			switch tc.wantStatus {
			case 503:
				if upstreamCalls != 0 || w.Body.String() != `{"code":503,"message":"服務暫時無法使用，請稍後再試"}` || logs.Len() == 0 {
					t.Fatalf("upstream=%d body=%s logs=%s", upstreamCalls, w.Body, logs.String())
				}
			case 500:
				if upstreamCalls != 0 || !strings.Contains(logs.String(), tc.logged) {
					t.Fatalf("upstream=%d body=%s logs=%s", upstreamCalls, w.Body, logs.String())
				}
			default:
				if upstreamCalls != 1 {
					t.Fatalf("upstream=%d", upstreamCalls)
				}
			}
		})
	}
}

func TestPendingDeletionKeepsFulfilmentAndDropsBusinessCapabilities(t *testing.T) {
	got := tokensOf(seller.ActiveCapabilities(seller.CapabilitiesOf(storeIn(seller.Closing))))
	if slices.Contains(got, "CAP_PRODUCT_MANAGE") || slices.Contains(got, "CAP_MARKETING") || !slices.Contains(got, "CAP_ORDER_FULFILL") {
		t.Fatalf("等待刪除的能力 = %v", got)
	}
}
