package gatewayproxy

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/Will413028/hawkr/backend/internal/legacy/accounttype"
	"github.com/Will413028/hawkr/backend/internal/legacy/sellerreason"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

var Prefixes = []string{"/api/v1/", "/webhook/", "/payment/", "/store_map/", "/atm-refund/", "/.well-known/"}

const (
	HeaderAccountID       = "X-Account-Id"
	HeaderAccountType     = "X-Account-Type"
	HeaderLoginRole       = "X-Login-Role"
	HeaderBuyerID         = "X-Buyer-Id"
	HeaderStoreID         = "X-Store-Id"
	HeaderSellerSuspended = "X-Seller-Suspended"

	HeaderSellerCapabilities = "X-Seller-Capabilities"
	headerActiveRole         = "X-Active-Role"
)

const (
	dialTimeout           = 5 * time.Second
	responseHeaderTimeout = 60 * time.Second
)

type Caller struct {
	Principal       identity.Principal
	BuyerID         int64
	StoreID         int64
	SellerSuspended string

	SellerCapabilities []seller.Capability
}

type CallerOf func(context.Context) (Caller, bool)

type BuyerLookup interface {
	CurrentBuyerID(context.Context, int64) (int64, error)
}

type SellerLookup interface {
	CurrentStore(context.Context, int64) (seller.Store, error)
}

func suspensionCode(st seller.Store) (string, error) {
	class, err := sellerreason.Classify(st.Sanctions)
	if err != nil {
		return "", err
	}
	switch class {
	case sellerreason.Governance:
		return "SUSPENDED_GOVERNANCE", nil
	case sellerreason.Admin:
		code, _, err := sellerreason.Of(st.Sanctions)
		return code, err
	case sellerreason.None:
	}
	return "", nil
}

func currentStoreOf(st seller.Store, statuses []seller.CapabilityStatus, c *Caller) error {
	suspended, err := suspensionCode(st)
	if err != nil {
		return err
	}
	caps := seller.ActiveCapabilities(statuses)
	if st.StoreID <= 0 || len(caps) == 0 {
		return fmt.Errorf("gatewayproxy：現任店家 %d 沒有任何能力（狀態 %q）", st.StoreID, st.Status)
	}
	known := seller.Capabilities()
	for _, cp := range caps {
		if !slices.Contains(known, cp) {
			return fmt.Errorf("gatewayproxy：不認得的店家能力 %q", cp)
		}
	}
	c.StoreID, c.SellerSuspended, c.SellerCapabilities = st.StoreID, suspended, caps
	return nil
}

func capabilitiesHeader(caps []seller.Capability) string {
	tokens := make([]string, len(caps))
	for i, cp := range caps {
		tokens[i] = string(cp)
	}
	return strings.Join(tokens, ",")
}

type forwarder struct {
	proxy    *httputil.ReverseProxy
	callerOf CallerOf
	buyers   BuyerLookup
	sellers  SellerLookup
	log      *slog.Logger
}

type resolvedCallerKey struct{}

func (f *forwarder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c, ok := f.callerOf(r.Context())
	c.BuyerID, c.StoreID, c.SellerSuspended, c.SellerCapabilities = 0, 0, "", nil
	var err error
	if ok && c.Principal.Kind == identity.PrincipalAccount {
		c.BuyerID, err = f.buyers.CurrentBuyerID(r.Context(), c.Principal.ID)
		if apperr.KindOf(err) == apperr.KindNotFound {
			f.log.ErrorContext(r.Context(), "gatewayproxy：存活的帳號沒有現任買家", "account_id", c.Principal.ID, "path", r.URL.Path)
			internalError(w)
			return
		}
		if err == nil && c.Principal.HasRole(identity.RoleSeller) {
			var st seller.Store
			st, err = f.sellers.CurrentStore(r.Context(), c.Principal.ID)
			if apperr.KindOf(err) == apperr.KindNotFound {
				f.log.ErrorContext(r.Context(), "gatewayproxy：有賣家角色的帳號沒有現任店家", "account_id", c.Principal.ID, "path", r.URL.Path)
				internalError(w)
				return
			}
			if err == nil {
				err = currentStoreOf(st, seller.CapabilitiesOf(st), &c)
			}
		}
	}
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		f.log.ErrorContext(r.Context(), "gatewayproxy：解析業務身分失敗", "path", r.URL.Path, "error", err)
		unavailable(w)
		return
	}
	if !ok {
		c = Caller{}
	}
	ctx := context.WithValue(r.Context(), resolvedCallerKey{}, c)
	f.proxy.ServeHTTP(w, r.WithContext(ctx))
}

func unavailable(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = w.Write([]byte(`{"code":503,"message":"服務暫時無法使用，請稍後再試"}`))
}

func internalError(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusInternalServerError)
	_, _ = w.Write([]byte(`{"code":500,"message":"系統錯誤，請稍後再試"}`))
}

func New(gatewayURL string, callerOf CallerOf, buyers BuyerLookup, sellers SellerLookup, tp trace.TracerProvider, log *slog.Logger) (http.Handler, error) {
	if callerOf == nil {
		return nil, errors.New("gatewayproxy：需要 CallerOf")
	}
	target, err := url.Parse(gatewayURL)
	if err != nil || target.Scheme == "" || target.Host == "" {
		return nil, fmt.Errorf("gatewayproxy：gateway 的網址 %q 不合法", gatewayURL)
	}
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           (&net.Dialer{Timeout: dialTimeout}).DialContext,
		ResponseHeaderTimeout: responseHeaderTimeout,
		MaxIdleConnsPerHost:   100,
		IdleConnTimeout:       90 * time.Second,
	}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.SetXForwarded()
			c, _ := pr.In.Context().Value(resolvedCallerKey{}).(Caller)
			ok := c.Principal.ID > 0
			StripSessionCredentials(pr.Out.Header)
			SetIdentity(pr.Out.Header, c, ok)
		},
		FlushInterval: -1,
		Transport: otelhttp.NewTransport(transport,
			otelhttp.WithTracerProvider(tp), otelhttp.WithPropagators(propagation.TraceContext{})),
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if errors.Is(err, context.Canceled) {
				return
			}
			log.ErrorContext(r.Context(), "gatewayproxy：轉給 gateway 失敗", "path", r.URL.Path, "error", err)
			unavailable(w)
		},
	}
	return &forwarder{proxy: proxy, callerOf: callerOf, buyers: buyers, sellers: sellers, log: log}, nil
}

const SessionCookie = "__Host-hk_session"

func StripSessionCredentials(h http.Header) {
	h.Del("Authorization")
	lines := h.Values("Cookie")
	if len(lines) == 0 {
		return
	}
	h.Del("Cookie")
	for _, line := range lines {
		var kept []string
		for part := range strings.SplitSeq(line, ";") {
			name, _, _ := strings.Cut(strings.TrimSpace(part), "=")
			if strings.TrimSpace(name) == SessionCookie {
				continue
			}
			if strings.TrimSpace(part) != "" {
				kept = append(kept, strings.TrimSpace(part))
			}
		}
		if len(kept) > 0 {
			h.Add("Cookie", strings.Join(kept, "; "))
		}
	}
}

func SetIdentity(h http.Header, c Caller, ok bool) {
	hint := h.Get(headerActiveRole)
	for _, k := range []string{HeaderAccountID, HeaderAccountType, HeaderLoginRole, headerActiveRole, HeaderBuyerID, HeaderStoreID, HeaderSellerSuspended, HeaderSellerCapabilities} {
		h.Del(k)
	}
	if !ok {
		return
	}
	h.Set(HeaderAccountID, strconv.FormatInt(c.Principal.ID, 10))
	if c.Principal.Kind == identity.PrincipalAdmin {
		h.Set(HeaderAccountType, strconv.Itoa(accounttype.Admin))
		h.Set(HeaderLoginRole, strconv.Itoa(accounttype.Admin))
		return
	}
	if c.BuyerID > 0 {
		h.Set(HeaderBuyerID, strconv.FormatInt(c.BuyerID, 10))
	}
	if c.Principal.HasRole(identity.RoleSeller) && c.StoreID > 0 {
		h.Set(HeaderStoreID, strconv.FormatInt(c.StoreID, 10))
		h.Set(HeaderSellerCapabilities, capabilitiesHeader(c.SellerCapabilities))
		if c.SellerSuspended != "" {
			h.Set(HeaderSellerSuspended, c.SellerSuspended)
		}
	}
	h.Set(HeaderAccountType, strconv.Itoa(accounttype.OfLiveAccount(c.Principal.Roles)))
	if v := accounttype.OfLoginRole(c.Principal, hint); v != 0 {
		h.Set(HeaderLoginRole, strconv.Itoa(v))
	}
}
