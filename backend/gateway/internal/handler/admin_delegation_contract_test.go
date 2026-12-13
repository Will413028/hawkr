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

func TestDelegationRedeem_CredentialExposureIsOnlyRedeem(t *testing.T) {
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
