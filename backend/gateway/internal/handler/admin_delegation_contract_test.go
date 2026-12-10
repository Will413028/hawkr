package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	accountpb "github.com/Will413028/hawkr/go-pkg/proto/account"
	"github.com/gin-gonic/gin"
	grpccodes "google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"
)

func newDelegationTestContext(t *testing.T, method, target, body string) (*httptest.ResponseRecorder, *gin.Context) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	c.Request = httptest.NewRequest(method, target, reader)
	c.Request.Header.Set("Content-Type", "application/json")
	return w, c
}

func decodeDelegationEnvelope(t *testing.T, body []byte) (int32, json.RawMessage) {
	t.Helper()
	var env struct {
		Code int32           `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatalf("回應不是合法 JSON：%v（body=%s）", err, body)
	}
	return env.Code, env.Data
}

func delegationJSONKeys(t *testing.T, raw json.RawMessage) []string {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("不是 JSON object：%v（raw=%s）", err, raw)
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func sampleSessionSummary() *accountpb.OperationSessionSummary {
	return &accountpb.OperationSessionSummary{
		SessionId:   "2701445580000001",
		DisplayCode: "OPS-000QLKYYT2O01",
		Target: &accountpb.DelegationTarget{
			StoreId:         "2685914682",
			SellerAccountId: "2685914682",
			StoreName:       "梨山盛花園",
		},
		Actor:         &accountpb.DelegationActor{AdminId: "2701338845", DisplayName: "Cora Chen"},
		Reason:        &accountpb.DelegationReason{Code: "seller_request", Label: "賣家請求（管理員記錄）", CaseReferenceRequired: true},
		CaseReference: "HK-2026-0817",
		Capabilities:  []string{"storefront.read", "products.read"},
		IssuedAt:      "2026-08-09T06:12:30Z",
		ExpiresAt:     "2026-08-09T06:42:30Z",
		Status:        "active",
		Revision:      0,
	}
}

func TestDelegationSessionData_CaseReferenceIsRequired(t *testing.T) {
	summary := sampleSessionSummary()
	summary.CaseReference = "HK-2026-0817"
	b, err := json.Marshal(toDelegationSessionData(summary))
	if err != nil {
		t.Fatalf("序列化失敗：%v", err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("不是 JSON object：%v", err)
	}
	raw, ok := m["caseReference"]
	if !ok {
		t.Fatalf("caseReference 欄位消失（undefined）；JSON=%s", b)
	}
	if string(raw) != `"HK-2026-0817"` {
		t.Fatalf("caseReference 應為案件編號，實際為 %s", raw)
	}
}

func TestDelegationSessionData_CaseReferenceUsesSessionValue(t *testing.T) {
	summary := sampleSessionSummary()
	summary.CaseReference = "HK-2026-0901"
	b, _ := json.Marshal(toDelegationSessionData(summary))
	if !strings.Contains(string(b), `"caseReference":"HK-2026-0901"`) {
		t.Fatalf("session 案件編號未出現在回應；JSON=%s", b)
	}
}

func TestDelegationSessionData_KeySet(t *testing.T) {
	b, _ := json.Marshal(toDelegationSessionData(sampleSessionSummary()))
	got := delegationJSONKeys(t, b)
	want := []string{
		"actor", "capabilities", "caseReference", "displayCode", "expiresAt",
		"issuedAt", "reason", "revision", "sessionId", "status", "target",
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("SessionSummary 欄位集合漂移：\ngot  %v\nwant %v", got, want)
	}
	for _, k := range []string{"caseReference", "issuedAt", "expiresAt", "status", "revision"} {
		if !strings.Contains(string(b), `"`+k+`"`) {
			t.Fatalf("九欄對帳欄位 %s 不在回應內；JSON=%s", k, b)
		}
	}
}

func TestDelegationSessionData_CapabilitiesNeverNull(t *testing.T) {
	summary := sampleSessionSummary()
	summary.Capabilities = nil
	b, _ := json.Marshal(toDelegationSessionData(summary))
	if !strings.Contains(string(b), `"capabilities":[]`) {
		t.Fatalf("capabilities 應為 []，實際 JSON=%s", b)
	}
}

func TestDelegationSessionData_ProjectionIsStable(t *testing.T) {
	summary := sampleSessionSummary()
	first, _ := json.Marshal(toDelegationSessionData(summary))
	second, _ := json.Marshal(toDelegationSessionData(summary))
	if string(first) != string(second) {
		t.Fatalf("兩次投影不等價：\n1: %s\n2: %s", first, second)
	}
}

func TestEndCurrentDelegatedOperation_NoCredentialStillEnds(t *testing.T) {
	w, c := newDelegationTestContext(t, http.MethodDelete, "/api/v1/admin/delegated-operations/current", "")
	h := &Holder{}
	h.EndCurrentDelegatedOperation(c)

	if w.Code != http.StatusOK {
		t.Fatalf("credential 缺席時必須回 200（回 401／404 會把工作區寫入永久封鎖），實際 %d", w.Code)
	}
	code, data := decodeDelegationEnvelope(t, w.Body.Bytes())
	if code != 0 {
		t.Fatalf("業務碼應為 0，實際 %d", code)
	}
	if keys := delegationJSONKeys(t, data); strings.Join(keys, ",") != "ended" {
		t.Fatalf("data 必須恰為 {\"ended\":true}，實際 keys=%v", keys)
	}
	if !strings.Contains(string(data), `"ended":true`) {
		t.Fatalf("ended 必須為 true，實際 %s", data)
	}
}

func TestGetCurrentDelegatedOperation_MissingCredential(t *testing.T) {
	w, c := newDelegationTestContext(t, http.MethodGet, "/api/v1/admin/delegated-operations/current", "")
	h := &Holder{}
	h.GetCurrentDelegatedOperation(c)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("HTTP 應為 401，實際 %d", w.Code)
	}
	code, _ := decodeDelegationEnvelope(t, w.Body.Bytes())
	if code != bizcode.DelegationCredentialInvalid {
		t.Fatalf("業務碼應為 %d，實際 %d", bizcode.DelegationCredentialInvalid, code)
	}
}

func TestRedeemDelegationHandoff_InvalidCodeAlwaysGone(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"body 非 JSON", "not-json"},
		{"缺欄位", `{}`},
		{"空字串", `{"handoffCode":""}`},
		{"前綴錯（用了 credential 的 dops_）", `{"handoffCode":"dops_9tJ0mQx7Kd2ZfVb3Rn8sYuC1Ea6Ph4Lw5Ti0Og2NkJ8"}`},
		{"長度不足", `{"handoffCode":"dhof_short"}`},
		{"含非 base64url 字元", `{"handoffCode":"dhof_4kR2sPy8Mf3ZgWc5Tn9uZvD1Fb7Qi6Nx8Uj0Rh3Pm!2"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, c := newDelegationTestContext(t, http.MethodPost,
				"/api/v1/admin/delegated-operations/handoff/redeem", tc.body)
			h := &Holder{}
			h.RedeemDelegationHandoff(c)

			if w.Code != http.StatusGone {
				t.Fatalf("HTTP 應為 410，實際 %d（body=%s）", w.Code, w.Body.String())
			}
			code, _ := decodeDelegationEnvelope(t, w.Body.Bytes())
			if code != bizcode.DelegationHandoffInvalid {
				t.Fatalf("業務碼應為 %d，實際 %d", bizcode.DelegationHandoffInvalid, code)
			}
		})
	}
}

func TestDelegationAdminEndpoints_RequireAdminIdentity(t *testing.T) {
	h := &Holder{}
	cases := []struct {
		name   string
		invoke func(c *gin.Context)
	}{
		{"preflight", h.GetDelegatedOperationPreflight},
		{"create", h.CreateDelegatedOperation},
		{"revoke", h.RevokeDelegatedOperation},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, c := newDelegationTestContext(t, http.MethodPost, "/api/v1/admin/delegated-operations", `{}`)
			tc.invoke(c)
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("HTTP 應為 401，實際 %d", w.Code)
			}
			code, _ := decodeDelegationEnvelope(t, w.Body.Bytes())
			if code != bizcode.DelegationAdminSessionRequired {
				t.Fatalf("業務碼應為 9261，實際 %d", code)
			}
		})
	}
}

func TestCreateDelegatedOperation_BodyValidation(t *testing.T) {
	const goodKey = "8f0e1c9a-2b74-4c11-9a1e-5d6f7a8b9c01"
	body := func(extra string) string {
		return `{"storeId":"2685914682","reasonCode":"seller_request","capabilities":["storefront.read"],"ttlSeconds":1800` + extra + `}`
	}
	cases := []struct {
		name     string
		key      string
		body     string
		wantCode int32
	}{
		{"缺 Idempotency-Key", "", body(`,"caseReference":"HK-2026-0817"`), bizcode.DelegationInvalidCommand},
		{"Idempotency-Key 太短", "abc", body(`,"caseReference":"HK-2026-0817"`), bizcode.DelegationInvalidCommand},
		{"caseReference 整個缺席", goodKey, body(``), bizcode.DelegationInvalidCommand},
		{"caseReference 為 null", goodKey, body(`,"caseReference":null`), bizcode.DelegationInvalidCommand},
		{"caseReference 空字串", goodKey, body(`,"caseReference":""`), bizcode.DelegationInvalidCommand},
		{"caseReference 沒有數字", goodKey, body(`,"caseReference":"seller call"`), bizcode.DelegationInvalidCommand},
		{"caseReference 太短", goodKey, body(`,"caseReference":"12"`), bizcode.DelegationInvalidCommand},
		{"storeId 含斜線", goodKey, `{"storeId":"268/914","reasonCode":"seller_request","capabilities":["storefront.read"],"ttlSeconds":1800,"caseReference":null}`, bizcode.DelegationInvalidCommand},
		{"reasonCode 缺席", goodKey, `{"storeId":"2685914682","capabilities":["storefront.read"],"ttlSeconds":1800,"caseReference":null}`, bizcode.DelegationInvalidCommand},
		{"capabilities 空陣列", goodKey, `{"storeId":"2685914682","reasonCode":"seller_request","capabilities":[],"ttlSeconds":1800,"caseReference":null}`, bizcode.DelegationInvalidCommand},
		{"capabilities 有未知 token", goodKey, `{"storeId":"2685914682","reasonCode":"seller_request","capabilities":["orders.write"],"ttlSeconds":1800,"caseReference":null}`, bizcode.DelegationInvalidCommand},
		{"capabilities 重複", goodKey, `{"storeId":"2685914682","reasonCode":"seller_request","capabilities":["posts.read","posts.read"],"ttlSeconds":1800,"caseReference":null}`, bizcode.DelegationInvalidCommand},
		{"ttlSeconds 缺席", goodKey, `{"storeId":"2685914682","reasonCode":"seller_request","capabilities":["storefront.read"],"caseReference":null}`, bizcode.DelegationInvalidCommand},
		{"ttlSeconds 越界", goodKey, `{"storeId":"2685914682","reasonCode":"seller_request","capabilities":["storefront.read"],"ttlSeconds":1801,"caseReference":null}`, bizcode.DelegationInvalidCommand},
		{"ttlSeconds 送 string", goodKey, `{"storeId":"2685914682","reasonCode":"seller_request","capabilities":["storefront.read"],"ttlSeconds":"1800","caseReference":null}`, bizcode.DelegationInvalidCommand},

		{"只勾 products.write（缺 products.read）→ 9287", goodKey,
			`{"storeId":"2685914682","reasonCode":"seller_request","capabilities":["products.write"],"ttlSeconds":1800,"caseReference":"HK-2026-0817"}`,
			bizcode.DelegationCapabilityDependencyIncomplete},
		{"只勾 posts.publish（缺兩項）→ 9287", goodKey,
			`{"storeId":"2685914682","reasonCode":"seller_request","capabilities":["posts.publish"],"ttlSeconds":1800,"caseReference":"HK-2026-0817"}`,
			bizcode.DelegationCapabilityDependencyIncomplete},
		{"依賴補齊後不再被本道擋下（走到下一道 ttl 檢查）", goodKey,
			`{"storeId":"2685914682","reasonCode":"seller_request","capabilities":["products.read","products.write"],"ttlSeconds":0,"caseReference":"HK-2026-0817"}`,
			bizcode.DelegationInvalidCommand},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, c := newDelegationTestContext(t, http.MethodPost, "/api/v1/admin/delegated-operations", tc.body)
			c.Set("accountId", int64(2701338845))
			if tc.key != "" {
				c.Request.Header.Set("Idempotency-Key", tc.key)
			}
			h := &Holder{}
			h.CreateDelegatedOperation(c)

			if w.Code != http.StatusBadRequest {
				t.Fatalf("HTTP 應為 400，實際 %d（body=%s）", w.Code, w.Body.String())
			}
			code, _ := decodeDelegationEnvelope(t, w.Body.Bytes())
			if code != tc.wantCode {
				t.Fatalf("業務碼應為 %d，實際 %d", tc.wantCode, code)
			}
		})
	}
}

func TestRevokeDelegatedOperation_PathAndBody(t *testing.T) {
	t.Run("sessionId 非數字 → 9277/410", func(t *testing.T) {
		w, c := newDelegationTestContext(t, http.MethodPost,
			"/api/v1/admin/delegated-operations/abc/revoke", `{"revokeReason":"測試"}`)
		c.Set("accountId", int64(2701338845))
		c.Params = gin.Params{{Key: "session_id", Value: "abc"}}
		c.Request.Header.Set("Idempotency-Key", "8f0e1c9a-2b74-4c11-9a1e-5d6f7a8b9c01")
		h := &Holder{}
		h.RevokeDelegatedOperation(c)

		if w.Code != http.StatusGone {
			t.Fatalf("HTTP 應為 410，實際 %d", w.Code)
		}
		code, _ := decodeDelegationEnvelope(t, w.Body.Bytes())
		if code != bizcode.DelegationSessionNotFound {
			t.Fatalf("業務碼應為 9277，實際 %d", code)
		}
	})

	t.Run("revokeReason 空白 → 9260/400", func(t *testing.T) {
		w, c := newDelegationTestContext(t, http.MethodPost,
			"/api/v1/admin/delegated-operations/2701445580000003/revoke", `{"revokeReason":"   "}`)
		c.Set("accountId", int64(2701338845))
		c.Params = gin.Params{{Key: "session_id", Value: "2701445580000003"}}
		c.Request.Header.Set("Idempotency-Key", "8f0e1c9a-2b74-4c11-9a1e-5d6f7a8b9c01")
		h := &Holder{}
		h.RevokeDelegatedOperation(c)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("HTTP 應為 400，實際 %d", w.Code)
		}
		code, _ := decodeDelegationEnvelope(t, w.Body.Bytes())
		if code != bizcode.DelegationInvalidCommand {
			t.Fatalf("業務碼應為 9260，實際 %d", code)
		}
	})

	t.Run("缺 Idempotency-Key → 9260/400", func(t *testing.T) {
		w, c := newDelegationTestContext(t, http.MethodPost,
			"/api/v1/admin/delegated-operations/2701445580000003/revoke", `{"revokeReason":"測試"}`)
		c.Set("accountId", int64(2701338845))
		c.Params = gin.Params{{Key: "session_id", Value: "2701445580000003"}}
		h := &Holder{}
		h.RevokeDelegatedOperation(c)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("HTTP 應為 400，實際 %d", w.Code)
		}
	})
}

func TestGetDelegatedOperationPreflight_StoreIDValidation(t *testing.T) {
	for _, storeID := range []string{"", " 2685914682", "268/914", "268\\914", "26859\x0014682", strings.Repeat("9", 129)} {
		w, c := newDelegationTestContext(t, http.MethodGet,
			"/api/v1/admin/sellers/x/delegated-operation/preflight", "")
		c.Set("accountId", int64(2701338845))
		c.Params = gin.Params{{Key: "store_id", Value: storeID}}
		h := &Holder{}
		h.GetDelegatedOperationPreflight(c)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("storeId=%q 應為 400，實際 %d", storeID, w.Code)
		}
	}
}

func TestDelegationCredential_HeaderStripped(t *testing.T) {
	_, c := newDelegationTestContext(t, http.MethodGet, "/api/v1/admin/delegated-operations/current", "")
	c.Request.Header.Set(HeaderOperationCredential, "dops_test")
	if got := delegationCredential(c); got != "dops_test" {
		t.Fatalf("應讀得到 credential，實際 %q", got)
	}
	if left := c.Request.Header.Get(HeaderOperationCredential); left != "" {
		t.Fatalf("credential header 應已被移除，實際還在：%q", left)
	}
}

func TestDelegationPreflightData_DeniedFieldsOnlyWhenDenied(t *testing.T) {
	allowed, _ := json.Marshal(DelegationPreflightData{
		Allowed:       true,
		ReasonOptions: []DelegationReasonOptionData{{Code: "seller_request", Label: "賣家請求"}},
		Capabilities:  []string{"storefront.read"},
		TTLSeconds:    1800,
		IdleSeconds:   900,
	})
	if strings.Contains(string(allowed), "deniedCode") || strings.Contains(string(allowed), "deniedLabel") {
		t.Fatalf("allowed:true 不該出現拒絕欄位：%s", allowed)
	}

	denied, _ := json.Marshal(DelegationPreflightData{
		Allowed:       false,
		ReasonOptions: []DelegationReasonOptionData{{Code: "seller_request", Label: "賣家請求"}},
		Capabilities:  []string{"storefront.read"},
		TTLSeconds:    1800,
		IdleSeconds:   900,
		DeniedCode:    bizcode.DelegationStoreNotOperable,
		DeniedLabel:   "此店家目前停權中，無法代行",
	})
	if !strings.Contains(string(denied), `"deniedCode":9272`) {
		t.Fatalf("allowed:false 必須帶 deniedCode：%s", denied)
	}
	if !strings.Contains(string(denied), `"ttlSeconds":1800`) || !strings.Contains(string(denied), `"idleSeconds":900`) {
		t.Fatalf("ttlSeconds／idleSeconds 必須是 JSON number：%s", denied)
	}
}

func TestDelegationCreateAndRedeem_CredentialExposureIsOnlyRedeem(t *testing.T) {
	create, _ := json.Marshal(DelegationCreateData{
		HandoffCode: "dhof_y",
		Session:     toDelegationSessionData(sampleSessionSummary()),
	})
	if keys := delegationJSONKeys(t, create); strings.Join(keys, ",") != "handoffCode,session" {
		t.Fatalf("create data 必須恰兩欄並列，實際 keys=%v", keys)
	}
	replayed, err := json.Marshal(DelegationCreateData{Session: toDelegationSessionData(sampleSessionSummary())})
	if err != nil {
		t.Fatal(err)
	}
	if keys := delegationJSONKeys(t, replayed); strings.Join(keys, ",") != "session" {
		t.Fatalf("已兌換後重放只回 session，實際 keys=%v", keys)
	}
	redeem, _ := json.Marshal(DelegationRedeemData{
		OperationCredential: "dops_x",
		Session:             toDelegationSessionData(sampleSessionSummary()),
	})
	if keys := delegationJSONKeys(t, redeem); strings.Join(keys, ",") != "operationCredential,session" {
		t.Fatalf("redeem data 必須是 credential ＋ session（summary 不攤平），實際 keys=%v", keys)
	}
	session, _ := json.Marshal(toDelegationSessionData(sampleSessionSummary()))
	for _, forbidden := range []string{"operationCredential", "handoffCode", "accessToken", "refreshToken", "sellerToken"} {
		if strings.Contains(string(session), forbidden) {
			t.Fatalf("SessionSummary 不得含 %s：%s", forbidden, session)
		}
	}
}

func TestDelegationGrpcFailure_RestoresBizCode(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   int32
	}{
		{
			"帶業務碼前綴 → 還原 9282／410",
			grpcstatus.Error(grpccodes.FailedPrecondition, "[9282] 此代行連結已失效，請回管理後台重新開始"),
			http.StatusGone, bizcode.DelegationHandoffInvalid,
		},
		{
			"帶業務碼前綴 → 還原 9268／409（登錄表沒收的碼塌縮 409，與既有行為一致）",
			grpcstatus.Error(grpccodes.FailedPrecondition, "[9268] 您已有進行中的代行工作階段"),
			http.StatusConflict, bizcode.DelegationConflictActorOtherStore,
		},
		{
			"沒有業務碼 → 9280／424",
			grpcstatus.Error(grpccodes.Unavailable, "connection refused"),
			http.StatusFailedDependency, bizcode.DelegationUpstreamUnavailable,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, c := newDelegationTestContext(t, http.MethodPost, "/api/v1/admin/delegated-operations", "")
			delegationGrpcFailure(c, "測試", tc.err)
			if w.Code != tc.wantStatus {
				t.Fatalf("HTTP 應為 %d，實際 %d（body=%s）", tc.wantStatus, w.Code, w.Body.String())
			}
			code, _ := decodeDelegationEnvelope(t, w.Body.Bytes())
			if code != tc.wantCode {
				t.Fatalf("業務碼應為 %d，實際 %d", tc.wantCode, code)
			}
		})
	}
}
