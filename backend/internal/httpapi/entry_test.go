package httpapi

import (
	"bufio"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"

	httpmoderation "github.com/Will413028/hawkr/backend/internal/httpapi/moderation"
	httpordering "github.com/Will413028/hawkr/backend/internal/httpapi/ordering"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type fakeAuth struct{}

var entryNow = time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC)

func (fakeAuth) Authenticate(_ context.Context, token string) (identity.Authenticated, error) {
	switch token {
	case "good":
		return identity.Authenticated{Principal: identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(7), Roles: []identity.Role{identity.RoleSeller}}}, nil
	case "session":
		return identity.Authenticated{
			Principal: identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(9)},
			Session:   &identity.SessionRef{ID: entrySessionID, Client: identity.ClientApp},
		}, nil
	case "new":
		return identity.Authenticated{Principal: identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(8)}}, nil
	case "admin":
		return identity.Authenticated{Principal: identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(3)}}, nil
	case "denied":
		return identity.Authenticated{}, apperr.ForUser(apperr.KindPermissionDenied, uitext.TestMessage(uitext.ZhTW, "這個 Google 帳號不能登入後台"))
	case "denied-bare":
		return identity.Authenticated{}, apperr.DeveloperOnly(apperr.KindPermissionDenied, "")
	case "boom":
		return identity.Authenticated{}, errors.New("db down")
	}
	return identity.Authenticated{}, apperr.DeveloperOnly(apperr.KindUnauthenticated, "login expired")
}

var entrySessionID = uuid.MustParse("01930000-0000-7000-8000-000000000001")

func TestSessionMiddlewarePutsTheSessionAndItsCredentialSourceInContext(t *testing.T) {
	t.Parallel()
	var got rpc.Session
	var ok bool
	probe := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got, ok = rpc.SessionFrom(r.Context()) })
	h := withSession(fakeAuth{}, probe)
	for name, tc := range map[string]struct {
		credential func(*http.Request)
		want       bool
		source     rpc.CredentialSource
	}{
		"Bearer": {func(r *http.Request) { r.Header.Set("Authorization", "Bearer session") }, true, rpc.CredentialBearer},
		"cookie": {func(r *http.Request) { r.AddCookie(&http.Cookie{Name: rpc.SessionCookie, Value: "session"}) }, true, rpc.CredentialCookie},
		"管理員":    {func(r *http.Request) { r.Header.Set("Authorization", "Bearer admin") }, false, 0},
		"訪客":     {func(*http.Request) {}, false, 0},
	} {
		got, ok = rpc.Session{}, false
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/x", nil)
		tc.credential(r)
		h.ServeHTTP(httptest.NewRecorder(), r)
		if ok != tc.want || ok && (got.ID != entrySessionID || got.Client != identity.ClientApp || got.Source != tc.source) {
			t.Errorf("%s：session = %+v ok=%v", name, got, ok)
		}
	}
}

var caller = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	p, ok := rpc.PrincipalFrom(r.Context())
	_, _ = fmt.Fprintf(w, "principal=%v ok=%v subject=%s", p.AccountID, ok, rpc.SubjectFrom(r.Context()))
})

const testOrigin = "https://web.example"

const probePath = "/hawkr.test.v1alpha1.TestPublicService/"

func entry(t *testing.T, probe http.Handler, services ...service) http.Handler {
	t.Helper()
	if probe != nil {
		services = append(services, service{path: probePath, handler: probe})
	}
	h, err := assemble(Deps{
		Identity: nil, Now: func() time.Time { return entryNow },
		Origins:    []string{testOrigin},
		OriginAuth: OriginAuth{Main: []byte("main-secret"), CI: []byte("ci-secret")},
		Logger:     slog.New(slog.DiscardHandler),
	}, services)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func entryWithAuth(t *testing.T, probe http.Handler) http.Handler {
	t.Helper()
	inner := http.NewServeMux()
	inner.Handle("/api/files/", probe)
	inner.Handle("/hawkr.identity.v1alpha1.IdentityAppService/", probe)
	inner.Handle("/hawkr.buyer.v1alpha1.BuyerAppService/", probe)
	return withSession(fakeAuth{}, inner)
}

func do(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestSessionMiddleware(t *testing.T) {
	h := entryWithAuth(t, caller)
	withCookie := func(token string) *http.Request {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/files/app/buyers/me", nil)
		r.AddCookie(&http.Cookie{Name: rpc.SessionCookie, Value: token})
		return r
	}
	withBearer := func(token string) *http.Request {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/files/app/buyers/me", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		return r
	}

	for _, r := range []*http.Request{withCookie("good"), withBearer("good")} {
		if rec := do(h, r); !strings.Contains(rec.Body.String(), "principal="+idfixture.Account(7).String()+" ok=true") || rec.Header().Get("Set-Cookie") != "" {
			t.Fatalf("有效的 token = %q，Set-Cookie %q", rec.Body, rec.Header().Get("Set-Cookie"))
		}
	}
	plain := do(h, withBearer("good")).Body.String()
	r := withBearer("good")
	r.Header.Set("X-Active-Role", "SELLER")
	if rec := do(h, r); rec.Body.String() != plain {
		t.Fatalf("帶 X-Active-Role 的結果 = %q，不帶是 %q", rec.Body, plain)
	}
	r = withCookie("dead")
	r.Header.Set("Authorization", "Bearer good")
	if rec := do(h, r); !strings.Contains(rec.Body.String(), "ok=true") {
		t.Fatalf("Bearer 應該優先：%q", rec.Body)
	}

	for _, r := range []*http.Request{withCookie("dead"), withBearer("dead")} {
		if rec := do(h, r); !strings.Contains(rec.Body.String(), "ok=false") || rec.Header().Get("Set-Cookie") != "" {
			t.Fatalf("無效的 token = %q，Set-Cookie %q", rec.Body, rec.Header().Get("Set-Cookie"))
		}
	}

	for _, r := range []*http.Request{
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/files/app/buyers/me?token=good", nil),
		func() *http.Request {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/files/app/buyers/me", nil)
			r.Header.Set("token", "good")
			r.Header.Set("Authorization", "good")
			r.AddCookie(&http.Cookie{Name: "__session", Value: "good"})
			return r
		}(),
	} {
		if rec := do(h, r); !strings.Contains(rec.Body.String(), "ok=false") {
			t.Fatalf("%s 被當成憑證：%q", r.URL, rec.Body)
		}
	}

	newBuyerRequest := func() *http.Request {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/hawkr.buyer.v1alpha1.BuyerAppService/GetProfile", nil)
		r.Header.Set("Authorization", "Bearer new")
		return r
	}
	if rec := do(h, newBuyerRequest()); !strings.Contains(rec.Body.String(), "principal="+idfixture.Account(8).String()+" ok=true") {
		t.Fatalf("新帳號 = %q", rec.Body)
	}
	r = newBuyerRequest()
	r.Header.Set("X-Active-Role", "SELLER")
	do(h, r)
	do(h, withBearer("good"))

	rec := do(h, withBearer("denied"))
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "不能登入後台") {
		t.Fatalf("REST 的 403 = %d %q", rec.Code, rec.Body)
	}
	r = httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/hawkr.identity.v1alpha1.IdentityAppService/GetSession", strings.NewReader("{}"))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer denied")
	if rec := do(h, r); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"code":"permission_denied"`) {
		t.Fatalf("Connect 的 403 = %d %q", rec.Code, rec.Body)
	}

	want := rpc.CommonText(t.Context(), connect.CodePermissionDenied).String()
	if want != "無權操作" {
		t.Fatalf("目錄的 PERMISSION_DENIED = %q", want)
	}
	if rec := do(h, withBearer("denied-bare")); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"message":"`+want+`"`) {
		t.Fatalf("REST 的 403（模組沒給文字）= %d %q", rec.Code, rec.Body)
	}
	r = httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/hawkr.identity.v1alpha1.IdentityAppService/GetSession", strings.NewReader("{}"))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer denied-bare")
	if rec := do(h, r); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), want) {
		t.Fatalf("Connect 的 403（模組沒給文字）= %d %q", rec.Code, rec.Body)
	}

	rec = do(h, withCookie("boom"))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"code":503`) {
		t.Fatalf("REST 的 503 = %d %q", rec.Code, rec.Body)
	}
	r = httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/hawkr.identity.v1alpha1.IdentityAppService/GetSession", strings.NewReader("{}"))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer boom")
	rec = do(h, r)
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"code":"unavailable"`) {
		t.Fatalf("Connect 的 503 = %d %q", rec.Code, rec.Body)
	}
}

func TestCrossOriginPreflightGetsNoCORSHeaders(t *testing.T) {
	h := entry(t, caller)
	for _, path := range []string{"/hawkr.identity.v1alpha1.IdentityAppService/GetSession", probePath + "Get"} {
		for _, origin := range []string{testOrigin, "https://evil.example"} {
			pre := httptest.NewRequestWithContext(t.Context(), http.MethodOptions, path, nil)
			pre.Header.Set("Origin", origin)
			pre.Header.Set("Access-Control-Request-Method", "POST")
			pre.Header.Set("Access-Control-Request-Headers", "content-type,connect-protocol-version")
			rec := do(h, pre)
			for k := range rec.Header() {
				if strings.HasPrefix(k, "Access-Control-") {
					t.Errorf("preflight %s from %s 回了 %s：%v", path, origin, k, rec.Header())
				}
			}
			get := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
			get.Header.Set("Origin", origin)
			rec = do(h, get)
			for k := range rec.Header() {
				if strings.HasPrefix(k, "Access-Control-") {
					t.Errorf("GET %s from %s 回了 %s：%v", path, origin, k, rec.Header())
				}
			}
		}
	}
}

func TestCSRF(t *testing.T) {
	h := entry(t, caller)
	post := func(path, site, origin string) int {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "https://api.example"+path, strings.NewReader("x"))
		if site != "" {
			r.Header.Set("Sec-Fetch-Site", site)
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		return do(h, r).Code
	}
	cases := []struct {
		name         string
		path         string
		site, origin string
		want         int
	}{
		{"別的網站以瀏覽器 POST", probePath + "Do", "cross-site", "https://evil.example", http.StatusForbidden},
		{"只有 Origin、不是自己的", probePath + "Do", "", "https://evil.example", http.StatusForbidden},
		{"自己的 web", probePath + "Do", "cross-site", testOrigin, http.StatusOK},
		{"App 與伺服器（沒有 Sec-Fetch-Site 與 Origin）", probePath + "Do", "", "", http.StatusOK},
		{"舊的金流回跳路徑不再豁免", "/payment/return", "cross-site", "https://pay.example", http.StatusForbidden},
		{"舊的超商回跳路徑不再豁免", "/store_map/return", "cross-site", "https://pay.example", http.StatusForbidden},
		{"舊的 ATM 退款回跳路徑不再豁免", "/atm-refund/return", "cross-site", "https://pay.example", http.StatusForbidden},
	}
	for _, c := range cases {
		if got := post(c.path, c.site, c.origin); got != c.want {
			t.Errorf("%s = %d，預期 %d", c.name, got, c.want)
		}
	}
}

func originAuth(key, p, ip, method, path string, ts time.Time) string {
	b, _ := json.Marshal(map[string]any{"v": 1, "p": p, "ip": ip, "ts": ts.Unix(), "m": method, "u": path})
	body := base64.RawURLEncoding.EncodeToString(b)
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte("hkorigin1:" + body))
	return body + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func TestRateLimitSubject(t *testing.T) {
	h := entry(t, caller)
	const path = probePath + "Get"
	cases := []struct {
		name   string
		header string
		want   string
	}{
		{"沒有簽章：連線的 IP", "", "subject=v:192.0.2.1"},
		{"網頁的 SSR", originAuth("main-secret", "ssr", "", "GET", path, entryNow), "subject=s:ssr"},
		{"SSR 代訪客呼叫", originAuth("main-secret", "visitor", "203.0.113.9", "GET", path, entryNow), "subject=v:203.0.113.9"},
		{"CI", originAuth("ci-secret", "ci", "", "GET", path, entryNow), "subject=s:ci"},
		{"CI 的金鑰不能簽訪客", originAuth("ci-secret", "visitor", "203.0.113.9", "GET", path, entryNow), "subject=v:192.0.2.1"},
		{"簽章綁在別的路徑", originAuth("main-secret", "ssr", "", "GET", probePath+"Other", entryNow), "subject=v:192.0.2.1"},
		{"過期", originAuth("main-secret", "ssr", "", "GET", path, entryNow.Add(-2*time.Minute)), "subject=v:192.0.2.1"},
		{"金鑰不對", originAuth("wrong", "ssr", "", "GET", path, entryNow), "subject=v:192.0.2.1"},
	}
	for _, c := range cases {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		if c.header != "" {
			r.Header.Set("X-HK-Origin-Auth", c.header)
		}
		if got := do(h, r).Body.String(); !strings.Contains(got, c.want) {
			t.Errorf("%s = %q，預期 %q", c.name, got, c.want)
		}
	}
}

func TestConnectIsRateLimitedByTier(t *testing.T) {
	if tierOf("/hawkr.content.v1alpha1.ContentPublicService/ListLiveBanners") != tierPublic ||
		tierOf("/hawkr.identity.v1alpha1.IdentityAppService/GetSession") != tierDefault ||
		tierOf("/hawkr.admin.content.v1alpha1.ContentAdminService/ListBanners") != tierDefault {
		t.Fatal("級別對錯了")
	}
	if tierPublic.limit("s:ssr") != 12000 || tierPublic.limit("v:1.2.3.4") != 600 || tierDefault.limit("s:ssr") != 300 {
		t.Fatal("SSR 的額度不對")
	}

	const path = "/hawkr.identity.v1alpha1.IdentityAppService/"
	h := entry(t, nil, service{path, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })})
	call := func() *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path+"GetSession", strings.NewReader("{}"))
		r.Header.Set("Content-Type", "application/json")
		return do(h, r)
	}
	for i := range tierDefault.visitor {
		if rec := call(); rec.Code != http.StatusOK {
			t.Fatalf("第 %d 次 = %d", i+1, rec.Code)
		}
	}
	rec := call()
	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), `"code":"resource_exhausted"`) ||
		!strings.Contains(rec.Body.String(), `"type":"google.rpc.RetryInfo"`) {
		t.Fatalf("超過額度 = %d %q", rec.Code, rec.Body)
	}
}

func TestFileRoutesAreRateLimitedAndUnknownOnesAreNotFound(t *testing.T) {
	const pattern = "GET /api/files/app/test/{id}"
	var served int
	h, err := assemble(Deps{
		Now: func() time.Time { return entryNow }, Origins: []string{testOrigin}, OriginAuth: OriginAuth{Main: []byte("main-secret"), CI: []byte("ci-secret")},
		Logger: slog.New(slog.DiscardHandler),
	}, nil, fileRoute{pattern: pattern, customer: testFileDeclaration("id"), handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { served++; w.WriteHeader(http.StatusOK) })})
	if err != nil {
		t.Fatal(err)
	}
	call := func() *httptest.ResponseRecorder {
		return do(h, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/files/app/test/1", nil))
	}
	for i := range tierDefault.visitor {
		if rec := call(); rec.Code != http.StatusOK {
			t.Fatalf("第 %d 次 = %d", i+1, rec.Code)
		}
	}
	rec := call()
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" || rec.Header().Get("Cache-Control") != "private, no-store" || served != tierDefault.visitor {
		t.Fatalf("超過額度 = %d retry-after=%q cache=%q served=%d", rec.Code, rec.Header().Get("Retry-After"), rec.Header().Get("Cache-Control"), served)
	}
	if rec := do(h, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/files/app/unknown", nil)); rec.Code != http.StatusNotFound {
		t.Fatalf("沒有的檔案路由 = %d", rec.Code)
	}
}

func TestEvidenceImagesUseTheirOwnQuotaAndLeaveTheAdminRPCQuota(t *testing.T) {
	var image fileRoute
	for _, route := range fileRoutes(Deps{Seller: &seller.Module{}, Logger: slog.New(slog.DiscardHandler)}) {
		if route.pattern == httpmoderation.EvidenceImageRoute {
			image = route
		}
	}
	if image.permission != adminperm.ModerationEvidenceSnapshotImagesGet || image.tier != tierEvidenceImage {
		t.Fatalf("evidence image route = %+v", image)
	}
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	image.handler = ok
	h, err := assemble(Deps{
		Now: func() time.Time { return entryNow }, Origins: []string{testOrigin}, OriginAuth: OriginAuth{Main: []byte("main-secret"), CI: []byte("ci-secret")},
		Logger: slog.New(slog.DiscardHandler),
	}, []service{{path: "/hawkr.admin.test.v1alpha1.TestAdminService/", handler: ok}}, image)
	if err != nil {
		t.Fatal(err)
	}
	read := func() int {
		return do(h, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/files/admin/moderation/evidence_snapshots/a/images/b", nil)).Code
	}
	for i := range tierEvidenceImage.visitor {
		if code := read(); code == http.StatusTooManyRequests {
			t.Fatalf("read %d was limited", i+1)
		}
	}
	if code := read(); code != http.StatusTooManyRequests {
		t.Fatalf("over the image quota = %d", code)
	}
	if rec := do(h, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/hawkr.admin.test.v1alpha1.TestAdminService/List", nil)); rec.Code != http.StatusOK {
		t.Fatalf("admin RPC after image reads = %d", rec.Code)
	}
}

func TestStreamsSurviveTheMiddlewareChain(t *testing.T) {
	const streamPath = "/hawkr.test.v1alpha1.TestAppService/"
	probe := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case streamPath + "Upgrade":
			conn, buf, err := http.NewResponseController(w).Hijack()
			if err != nil {
				http.Error(w, "hijack："+err.Error(), http.StatusInternalServerError)
				return
			}
			defer func() { _ = conn.Close() }()
			if _, err := fmt.Fprint(buf, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n"); err != nil {
				t.Error(err)
				return
			}
			_ = buf.Flush()
		case streamPath + "Stream":
			_, _ = fmt.Fprint(w, "data: first\n\n")
			if err := http.NewResponseController(w).Flush(); err != nil {
				_, _ = fmt.Fprint(w, "flush："+err.Error())
			}
			<-r.Context().Done()
		}
	})
	srv := httptest.NewServer(entry(t, nil, service{path: streamPath, handler: probe}))
	defer srv.Close()

	conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := fmt.Fprint(conn, "GET "+streamPath+"Upgrade HTTP/1.1\r\nHost: x\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("WebSocket 的 upgrade = %v, %v", resp, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+streamPath+"Stream", nil)
	sse, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sse.Body.Close() }()
	line, err := bufio.NewReader(sse.Body).ReadString('\n')
	if err != nil || line != "data: first\n" {
		t.Fatalf("SSE 的第一筆 = %q, %v", line, err)
	}
}

func TestEntryStartsItsOwnTrace(t *testing.T) {
	h := entry(t, caller)
	const clientTrace = "4bf92f3577b34da6a3ce929d0e0e4736"
	ids := map[string]bool{}
	for range 2 {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, probePath+"Get", nil)
		r.Header.Set("traceparent", "00-"+clientTrace+"-00f067aa0ba902b7-01")
		id := do(h, r).Header().Get("X-Trace-Id")
		if id == "" || id == clientTrace {
			t.Fatalf("X-Trace-Id = %q", id)
		}
		ids[id] = true
	}
	if len(ids) != 2 {
		t.Fatal("兩個請求的 trace id 相同")
	}
}

func TestAuthenticatedRateSubjectOverridesOriginAndIP(t *testing.T) {
	keys := OriginAuth{Main: []byte("main-secret")}
	h := withSession(fakeAuth{}, withSubject(keys, ClientIP{}, func() time.Time { return entryNow }, caller))
	for _, tc := range []struct{ token, want string }{{"good", "a:" + idfixture.Account(7).String()}, {"admin", "m:" + idfixture.Admin(3).String()}, {"dead", "v:192.0.2.1"}} {
		r := httptest.NewRequestWithContext(t.Context(), "GET", "/api/files/app/buyers/me", nil)
		r.RemoteAddr = "192.0.2.1:1234"
		r.Header.Set("Authorization", "Bearer "+tc.token)
		if tc.token != "dead" {
			payload, _ := json.Marshal(originAuthPayload{V: 1, P: "ssr", TS: entryNow.Unix(), M: r.Method, U: r.URL.Path})
			body := base64.RawURLEncoding.EncodeToString(payload)
			mac := hmac.New(sha256.New, keys.Main)
			mac.Write([]byte(originAuthDomain + body))
			r.Header.Set(originAuthHeader, body+"."+base64.RawURLEncoding.EncodeToString(mac.Sum(nil)))
		}
		if got := do(h, r).Body.String(); !strings.Contains(got, "subject="+tc.want) {
			t.Fatalf("%s: %s", tc.token, got)
		}
	}
}

func TestClientIPIsInTheContextForGuestsAndSignedInRequests(t *testing.T) {
	var got string
	probe := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = rpc.ClientIPFrom(r.Context())
		_, _ = fmt.Fprintf(w, "subject=%s", rpc.SubjectFrom(r.Context()))
	})
	for name, c := range map[string]struct {
		clientIP ClientIP
		header   string
		token    string
		want     string
		subject  string
	}{
		"訪客，連線位址":                {ClientIP{}, "", "", "192.0.2.1", "v:192.0.2.1"},
		"已登入，連線位址":               {ClientIP{}, "", "good", "192.0.2.1", "a:" + idfixture.Account(7).String()},
		"訪客，CDN 的 header":        {ClientIP{Header: "CF-Connecting-IP"}, "198.51.100.4", "", "198.51.100.4", "v:198.51.100.4"},
		"已登入，CDN 的 header":       {ClientIP{Header: "CF-Connecting-IP"}, "198.51.100.4", "good", "198.51.100.4", "a:" + idfixture.Account(7).String()},
		"沒有設定 header 時不讀 header": {ClientIP{}, "198.51.100.4", "", "192.0.2.1", "v:192.0.2.1"},
	} {
		got = ""
		h := withSession(fakeAuth{}, withSubject(OriginAuth{}, c.clientIP, func() time.Time { return entryNow }, probe))
		r := httptest.NewRequestWithContext(t.Context(), "GET", "/api/files/app/buyers/me", nil)
		r.RemoteAddr = "192.0.2.1:1234"
		if c.header != "" {
			r.Header.Set("CF-Connecting-IP", c.header)
		}
		if c.token != "" {
			r.Header.Set("Authorization", "Bearer "+c.token)
		}
		body := do(h, r).Body.String()
		if got != c.want || !strings.Contains(body, "subject="+c.subject) {
			t.Errorf("%s：ip=%q body=%s", name, got, body)
		}
	}
}

func testFileDeclaration(wildcards ...string) *fileDeclaration {
	declared := fields{}
	for _, name := range wildcards {
		declared[name] = field{relationOwned, refusalNotFound}
	}
	return &fileDeclaration{identities: rpc.CallerAccount, fields: declared}
}

func testSellerFileDeclaration(identities rpc.CallerIdentity, access rpc.SellerAccess) *fileDeclaration {
	d := testFileDeclaration("id")
	d.identities, d.seller = identities, access
	return d
}

func TestFileRoutesMustDeclareWhoMayCall(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	withCapability := rpc.AtResolver(seller.CapOrderFulfill)
	for name, route := range map[string]fileRoute{
		"後台路由沒有宣告權限":    {pattern: "GET /api/files/admin/x/{id}", handler: ok},
		"後台路由宣告不在目錄的權限": {pattern: "GET /api/files/admin/x/{id}", handler: ok, permission: "seller.no_such.get"},
		"非後台路由宣告了權限":    {pattern: "GET /api/files/app/x/{id}", handler: ok, permission: adminperm.SellerKYCDocumentsGet, customer: testFileDeclaration("id")},
		"顧客路由沒有宣告":      {pattern: "GET /api/files/app/x/{id}", handler: ok},
		"顧客路由的路徑欄位沒有歸類": {pattern: "GET /api/files/app/x/{id}", handler: ok, customer: testFileDeclaration()},
		"顧客路由沒有可用身分":    {pattern: "GET /api/files/app/x/{id}", handler: ok, customer: &fileDeclaration{fields: testFileDeclaration("id").fields}},
		"後台路由帶顧客宣告":     {pattern: "GET /api/files/admin/x/{id}", handler: ok, permission: adminperm.SellerKYCDocumentsGet, customer: testFileDeclaration("id")},
		"有賣家能力卻沒有店家身分":  {pattern: "GET /api/files/app/x/{id}", handler: ok, customer: testSellerFileDeclaration(rpc.CallerAccount, withCapability)},
		"含店家身分卻沒有賣家宣告":  {pattern: "GET /api/files/app/x/{id}", handler: ok, customer: testSellerFileDeclaration(rpc.CallerStoreOptional, rpc.SellerAccess{})},
		"賣家宣告沒有檢查位置":    {pattern: "GET /api/files/app/x/{id}", handler: ok, customer: testSellerFileDeclaration(rpc.CallerStore, rpc.SellerAccess{Capability: seller.CapOrderFulfill})},
	} {
		if _, err := assemble(Deps{Logger: slog.New(slog.DiscardHandler)}, nil, route); err == nil {
			t.Errorf("%s：assemble 應該失敗", name)
		}
	}
	valid := fileRoute{pattern: "GET /api/files/admin/x/{id}", handler: ok, permission: adminperm.SellerKYCDocumentsGet}
	if _, err := assemble(Deps{Logger: slog.New(slog.DiscardHandler)}, nil, valid); err != nil {
		t.Fatalf("合法的宣告：%v", err)
	}
}

func TestCustomerFileRoutesReceiveTheirDeclarationAndBackOfficeRoutesDoNot(t *testing.T) {
	var got error
	probe := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, got = rpc.Caller{}.Account(r.Context())
	})
	h, err := assemble(Deps{Logger: slog.New(slog.DiscardHandler)}, nil,
		fileRoute{pattern: "GET /api/files/app/x/{id}", handler: probe, customer: testFileDeclaration("id")},
		fileRoute{pattern: "GET /api/files/admin/x/{id}", handler: probe, permission: adminperm.SellerKYCDocumentsGet})
	if err != nil {
		t.Fatal(err)
	}
	do(h, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/files/app/x/1", nil))
	if !errors.Is(got, rpc.ErrNoPrincipal) {
		t.Fatalf("顧客檔案路由要拿得到宣告、只因沒有登入而失敗：%v", got)
	}
	got = nil
	admin := rpc.WithPrincipal(t.Context(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(1), AdminRoles: []adminperm.Role{adminperm.RoleOwner}})
	do(h, httptest.NewRequestWithContext(admin, http.MethodGet, "/api/files/admin/x/1", nil))
	if got == nil || !strings.Contains(got.Error(), "沒有呼叫者宣告") {
		t.Fatalf("後台檔案路由不能有顧客宣告：%v", got)
	}
}

type fileRouteStores struct{ asked []seller.Capability }

func (f *fileRouteStores) CurrentStore(context.Context, uuid.UUID) (seller.Store, error) {
	f.asked = append(f.asked, "")
	return seller.Store{}, nil
}

func (f *fileRouteStores) ActingStore(_ context.Context, _ uuid.UUID, c seller.Capability) (seller.Store, error) {
	f.asked = append(f.asked, c)
	return seller.Store{}, nil
}

func TestEvidenceFileRouteAsksForTheStoreWithOrderFulfillment(t *testing.T) {
	routes := fileRoutes(Deps{Logger: slog.New(slog.DiscardHandler), Ordering: &ordering.Module{}, Buyer: &buyer.Module{}, Seller: &seller.Module{}})
	i := slices.IndexFunc(routes, func(f fileRoute) bool { return f.pattern == httpordering.EvidenceRoute })
	if i < 0 {
		t.Fatal("沒有訂單佐證的檔案路由")
	}
	route := routes[i]
	stores := &fileRouteStores{}
	var got error
	route.handler = http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _, got = rpc.NewCaller(nil, stores).OptionalStoreOf(r.Context(), idfixture.Account(1))
	})
	h, err := assemble(Deps{Logger: slog.New(slog.DiscardHandler)}, nil, route)
	if err != nil {
		t.Fatal(err)
	}
	path := strings.NewReplacer("{", "", "}", "").Replace(strings.TrimPrefix(route.pattern, "GET "))
	do(h, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
	if got != nil || !slices.Equal(stores.asked, []seller.Capability{seller.CapOrderFulfill}) {
		t.Fatalf("要店家的能力 = %q（%v），預期 %q", stores.asked, got, seller.CapOrderFulfill)
	}
}

func TestSessionFailureResponsesNegotiateTheLocale(t *testing.T) {
	h := entryWithAuth(t, caller)
	for name, path := range map[string]string{
		"REST":    "/api/files/app/buyers/me",
		"Connect": "/hawkr.identity.v1alpha1.IdentityAppService/GetSession",
	} {
		for status, token := range map[int]string{http.StatusServiceUnavailable: "boom", http.StatusForbidden: "denied-bare"} {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader("{}"))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Authorization", "Bearer "+token)
			r.Header.Set("Accept-Language", "en")
			rec := do(h, r)
			if rec.Code != status || !slices.Contains(rec.Header().Values("Vary"), "Accept-Language") {
				t.Errorf("%s %d：status=%d Vary=%v", name, status, rec.Code, rec.Header().Values("Vary"))
			}
		}
	}
}

func TestVisitorClientIPComesFromAValidOriginSignature(t *testing.T) {
	keys := OriginAuth{Main: []byte("main-secret")}
	var clientIP, connectionIP string
	probe := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		clientIP, connectionIP = rpc.ClientIPFrom(r.Context()), rpc.ConnectionIPFrom(r.Context())
	})
	h := withSession(fakeAuth{}, withSubject(keys, ClientIP{}, func() time.Time { return entryNow }, probe))
	for name, c := range map[string]struct {
		persona, ip, key, token, want string
	}{
		"訪客簽章":      {"visitor", "203.0.113.50", "main-secret", "", "203.0.113.50"},
		"已登入的訪客簽章":  {"visitor", "203.0.113.50", "main-secret", "good", "203.0.113.50"},
		"IPv6 不遮罩":  {"visitor", "2001:db8::1", "main-secret", "", "2001:db8::1"},
		"簽章金鑰錯誤":    {"visitor", "203.0.113.50", "other-secret", "", "192.0.2.1"},
		"簽章的 IP 壞掉": {"visitor", "not-an-ip", "main-secret", "", "192.0.2.1"},
		"SSR 簽章":    {"ssr", "203.0.113.50", "main-secret", "", "192.0.2.1"},
	} {
		clientIP, connectionIP = "", ""
		r := httptest.NewRequestWithContext(t.Context(), "GET", "/api/files/app/buyers/me", nil)
		r.RemoteAddr = "192.0.2.1:1234"
		payload, _ := json.Marshal(originAuthPayload{V: 1, P: c.persona, IP: c.ip, TS: entryNow.Unix(), M: r.Method, U: r.URL.Path})
		body := base64.RawURLEncoding.EncodeToString(payload)
		mac := hmac.New(sha256.New, []byte(c.key))
		mac.Write([]byte(originAuthDomain + body))
		r.Header.Set(originAuthHeader, body+"."+base64.RawURLEncoding.EncodeToString(mac.Sum(nil)))
		if c.token != "" {
			r.Header.Set("Authorization", "Bearer "+c.token)
		}
		do(h, r)
		if clientIP != c.want || connectionIP != "192.0.2.1" {
			t.Errorf("%s：ClientIP = %q（預期 %q），ConnectionIP = %q", name, clientIP, c.want, connectionIP)
		}
	}
}

func TestAuthRateLimitKeysOnTheConnectionIP(t *testing.T) {
	l := newRateLimiter(func() time.Time { return entryNow })
	h := withAuthRateLimit(l, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	call := func(connectionIP, clientIP string) int {
		r := httptest.NewRequestWithContext(t.Context(), "GET", "/api/auth/x", nil)
		r = r.WithContext(rpc.WithClientIP(rpc.WithConnectionIP(r.Context(), connectionIP), clientIP))
		return do(h, r).Code
	}
	for i := range tierAuth.visitor {
		if code := call("192.0.2.1", fmt.Sprintf("203.0.113.%d", i)); code != http.StatusOK {
			t.Fatalf("第 %d 次：%d", i+1, code)
		}
	}
	if code := call("192.0.2.1", "203.0.113.200"); code != http.StatusTooManyRequests {
		t.Fatalf("簽章的訪客 IP 不能換出新的額度：%d", code)
	}
	if code := call("192.0.2.2", "203.0.113.200"); code != http.StatusOK {
		t.Fatalf("另一個連線 IP 有自己的額度：%d", code)
	}
}
