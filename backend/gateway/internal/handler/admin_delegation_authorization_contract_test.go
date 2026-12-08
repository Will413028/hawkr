package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	grpcclient "github.com/Will413028/hawkr/gateway/internal/grpc"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	accountpb "github.com/Will413028/hawkr/go-pkg/proto/account"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
)

type authorizationStub struct {
	accountpb.DelegationServiceClient

	grants  []*accountpb.GrantDelegationAuthorizationRequest
	updates []*accountpb.UpdateDelegationAuthorizationRequest
	revokes []*accountpb.RevokeDelegationAuthorizationRequest
	lists   []*accountpb.ListDelegationAuthorizationsRequest
}

func (s *authorizationStub) ListDelegationAuthorizations(ctx context.Context, in *accountpb.ListDelegationAuthorizationsRequest, opts ...grpc.CallOption) (*accountpb.ListDelegationAuthorizationsResponse, error) {
	s.lists = append(s.lists, in)
	return &accountpb.ListDelegationAuthorizationsResponse{
		Code:     0,
		Records:  []*accountpb.DelegationAuthorization{sampleAuthorization()},
		Total:    "1",
		Page:     "1",
		PageSize: "20",
	}, nil
}

func (s *authorizationStub) GetDelegationAuthorization(ctx context.Context, in *accountpb.GetDelegationAuthorizationRequest, opts ...grpc.CallOption) (*accountpb.GetDelegationAuthorizationResponse, error) {
	return &accountpb.GetDelegationAuthorizationResponse{
		Code: 0,
		Data: &accountpb.GetDelegationAuthorizationData{
			Exists:             true,
			Authorization:      sampleAuthorization(),
			ActiveSessionCount: "2",
		},
	}, nil
}

func (s *authorizationStub) GrantDelegationAuthorization(ctx context.Context, in *accountpb.GrantDelegationAuthorizationRequest, opts ...grpc.CallOption) (*accountpb.GrantDelegationAuthorizationResponse, error) {
	s.grants = append(s.grants, in)
	return &accountpb.GrantDelegationAuthorizationResponse{
		Code: 0,
		Data: &accountpb.GrantDelegationAuthorizationData{
			Authorization: sampleAuthorization(),
			Outcome:       "created",
		},
	}, nil
}

func (s *authorizationStub) UpdateDelegationAuthorization(ctx context.Context, in *accountpb.UpdateDelegationAuthorizationRequest, opts ...grpc.CallOption) (*accountpb.UpdateDelegationAuthorizationResponse, error) {
	s.updates = append(s.updates, in)
	return &accountpb.UpdateDelegationAuthorizationResponse{
		Code: 0,
		Data: &accountpb.UpdateDelegationAuthorizationData{Authorization: sampleAuthorization()},
	}, nil
}

func (s *authorizationStub) RevokeDelegationAuthorization(ctx context.Context, in *accountpb.RevokeDelegationAuthorizationRequest, opts ...grpc.CallOption) (*accountpb.RevokeDelegationAuthorizationResponse, error) {
	s.revokes = append(s.revokes, in)
	return &accountpb.RevokeDelegationAuthorizationResponse{
		Code: 0,
		Data: &accountpb.RevokeDelegationAuthorizationData{
			Authorization:  sampleAuthorization(),
			AlreadyRevoked: false,
		},
	}, nil
}

func (s *authorizationStub) ListDelegationAuthorizationHistory(ctx context.Context, in *accountpb.ListDelegationAuthorizationHistoryRequest, opts ...grpc.CallOption) (*accountpb.ListDelegationAuthorizationHistoryResponse, error) {
	return &accountpb.ListDelegationAuthorizationHistoryResponse{
		Code:     0,
		Records:  []*accountpb.DelegationAuthorizationAuditEntry{sampleAuthorizationAuditEntry()},
		Total:    "1",
		Page:     "1",
		PageSize: "20",
	}, nil
}

func sampleAuthorization() *accountpb.DelegationAuthorization {
	return &accountpb.DelegationAuthorization{
		Id:                         "7495464541774413824",
		TargetStoreId:              "2685914682",
		Source:                     "contract",
		SourceReference:            "HK-CONTRACT-2026-0031",
		GrantedCapabilities:        []string{"products.read", "products.write"},
		EffectiveFrom:              "2026-08-19T02:00:00Z",
		ApprovedByAdminId:          "2701338845",
		ApprovedByAdminDisplayName: "carl@example.com",
		ApprovedAt:                 "2026-08-19T02:00:00Z",
		Effective:                  true,
		CreatedAt:                  "2026-08-19T02:00:00Z",
		UpdatedAt:                  "2026-08-19T02:00:00Z",
	}
}

func sampleAuthorizationAuditEntry() *accountpb.DelegationAuthorizationAuditEntry {
	return &accountpb.DelegationAuthorizationAuditEntry{
		Id:                "7495464600540807168",
		AuthorizationId:   "7495464541774413824",
		TargetStoreId:     "2685914682",
		Action:            "GRANT",
		ActionLabel:       "開通授權",
		ActorAdminId:      "2701338845",
		ActorDisplayName:  "carl@example.com",
		OperationReason:   "依合約開通商品代管",
		CapabilitiesAfter: []string{"products.read", "products.write"},
		CreatedAt:         "2026-08-19T02:00:00Z",
	}
}

func newAuthorizationHolder(stub *authorizationStub) *Holder {
	return &Holder{Account: grpcclient.NewAccountDelegationClientForTest(stub)}
}

const authorizationIdempotencyKey = "8f0e1c9a-2b74-4c11-9a1e-5d6f7a8b9c01"

func validGrantBody(extra string) string {
	return `{"storeId":"2685914682","source":"contract","sourceReference":"HK-CONTRACT-2026-0031",` +
		`"grantedCapabilities":["products.read","products.write"],"operationReason":"依合約開通商品代管"` + extra + `}`
}

func TestDelegationAuthorizationData_KeySet(t *testing.T) {
	b, _ := json.Marshal(toDelegationAuthorizationData(sampleAuthorization()))
	got := delegationJSONKeys(t, b)
	want := []string{
		"approvedAt", "approvedByAdminId", "approvedByAdminName", "createdAt",
		"effective", "effectiveFrom", "effectiveUntil", "grantedCapabilities",
		"id", "revokeReason", "revokedAt", "revokedByAdminId", "revokedByAdminName",
		"source", "sourceReference", "storeId", "updatedAt",
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("授權列欄位集合漂移：\ngot  %v\nwant %v", got, want)
	}
}

func TestDelegationAuthorizationData_NullableFieldsSurvive(t *testing.T) {
	b, _ := json.Marshal(toDelegationAuthorizationData(sampleAuthorization()))
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("不是 JSON object：%v", err)
	}
	for _, k := range []string{"effectiveUntil", "revokedAt", "revokedByAdminId", "revokedByAdminName", "revokeReason"} {
		raw, ok := m[k]
		if !ok {
			t.Fatalf("%s 欄位消失（undefined）；JSON=%s", k, b)
		}
		if string(raw) != "null" {
			t.Fatalf("%s 應為 null，實際 %s", k, raw)
		}
	}

	withValues := sampleAuthorization()
	withValues.EffectiveUntil = proto.String("2026-12-31T23:59:59Z")
	withValues.RevokedAt = proto.String("2026-09-01T00:00:00Z")
	withValues.RevokedByAdminId = proto.String("2701338846")
	withValues.RevokedByAdminDisplayName = proto.String("amy@example.com")
	withValues.RevokeReason = proto.String("合約終止")
	vb, _ := json.Marshal(toDelegationAuthorizationData(withValues))
	for _, want := range []string{
		`"effectiveUntil":"2026-12-31T23:59:59Z"`, `"revokedAt":"2026-09-01T00:00:00Z"`,
		`"revokedByAdminId":"2701338846"`, `"revokedByAdminName":"amy@example.com"`,
		`"revokeReason":"合約終止"`,
	} {
		if !strings.Contains(string(vb), want) {
			t.Fatalf("缺 %s；JSON=%s", want, vb)
		}
	}
}

func TestDelegationAuthorizationData_ArraysNeverNull(t *testing.T) {
	a := sampleAuthorization()
	a.GrantedCapabilities = nil
	b, _ := json.Marshal(toDelegationAuthorizationData(a))
	if !strings.Contains(string(b), `"grantedCapabilities":[]`) {
		t.Fatalf("grantedCapabilities 應為 []，實際 JSON=%s", b)
	}

	e := sampleAuthorizationAuditEntry()
	e.CapabilitiesBefore, e.CapabilitiesAfter = nil, nil
	eb, _ := json.Marshal(toDelegationAuthorizationHistoryEntry(e))
	if !strings.Contains(string(eb), `"capabilitiesBefore":[]`) || !strings.Contains(string(eb), `"capabilitiesAfter":[]`) {
		t.Fatalf("稽核列的兩個能力陣列應為 []，實際 JSON=%s", eb)
	}

	rb, _ := json.Marshal(DelegationAuthorizationRevokeData{
		Authorization:     toDelegationAuthorizationData(sampleAuthorization()),
		RevokedSessionIDs: []string{},
	})
	if !strings.Contains(string(rb), `"revokedSessionIds":[]`) {
		t.Fatalf("revokedSessionIds 應為 []，實際 JSON=%s", rb)
	}
}

func TestDelegationAuthorizationData_ProjectionIsStable(t *testing.T) {
	a := sampleAuthorization()
	first, _ := json.Marshal(toDelegationAuthorizationData(a))
	second, _ := json.Marshal(toDelegationAuthorizationData(a))
	if string(first) != string(second) {
		t.Fatalf("兩次投影不等價：\n1: %s\n2: %s", first, second)
	}
}

func TestDelegationAuthorizationHistoryEntry_KeySet(t *testing.T) {
	b, _ := json.Marshal(toDelegationAuthorizationHistoryEntry(sampleAuthorizationAuditEntry()))
	got := delegationJSONKeys(t, b)
	want := []string{
		"action", "actionLabel", "actorAdminId", "actorDisplayName", "authorizationId",
		"capabilitiesAfter", "capabilitiesBefore", "createdAt", "effectiveUntilAfter",
		"effectiveUntilBefore", "id", "operationReason", "source", "sourceReference", "storeId",
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("稽核列欄位集合漂移：\ngot  %v\nwant %v", got, want)
	}
}

func TestListDelegationCapabilities_Catalog(t *testing.T) {
	w, c := newDelegationTestContext(t, http.MethodGet, "/api/v1/admin/delegated-operations/capabilities", "")
	c.Set("accountId", int64(2701338845))
	(&Holder{}).ListDelegationCapabilities(c)

	if w.Code != http.StatusOK {
		t.Fatalf("HTTP 應為 200，實際 %d（body=%s）", w.Code, w.Body.String())
	}
	_, data := decodeDelegationEnvelope(t, w.Body.Bytes())
	var out DelegationCapabilityCatalogData
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("data 解析失敗：%v", err)
	}
	if len(out.Capabilities) != 10 {
		t.Fatalf("目錄應有 10 個能力，實得 %d", len(out.Capabilities))
	}

	byValue := map[string]DelegationCapabilityDescriptor{}
	for _, d := range out.Capabilities {
		byValue[d.Value] = d
		if d.Risk != "low" && d.Risk != "medium" && d.Risk != "high" {
			t.Errorf("%s 的 risk = %q，必須是 low／medium／high", d.Value, d.Risk)
		}
	}
	if got := byValue["products.publish"].DependsOn; len(got) != 2 || got[0] != "products.read" || got[1] != "products.write" {
		t.Errorf("products.publish 的 dependsOn = %v", got)
	}
	if got := byValue["orders.read"]; got.Risk != "high" {
		t.Errorf("orders.read 必須是 high（唯讀但每次揭露都落 PII 稽核），實際 %q", got.Risk)
	}
	if got := byValue["media.upload"]; got.Risk != "low" || len(got.DependsOn) != 0 {
		t.Errorf("media.upload 必須是 low 且無依賴，實際 %+v", got)
	}
	if !strings.Contains(string(data), `"value":"orders.read","risk":"high","dependsOn":[]`) {
		t.Errorf("無依賴的能力必須輸出 dependsOn:[]；JSON=%s", data)
	}
}

func TestDelegationAuthorizationEndpoints_RequireAdminIdentity(t *testing.T) {
	h := &Holder{}
	cases := []struct {
		name   string
		invoke func(c *gin.Context)
	}{
		{"capabilities", h.ListDelegationCapabilities},
		{"list", h.ListDelegationAuthorizations},
		{"get", h.GetDelegationAuthorization},
		{"grant", h.GrantDelegationAuthorization},
		{"update", h.UpdateDelegationAuthorization},
		{"revoke", h.RevokeDelegationAuthorization},
		{"history", h.ListDelegationAuthorizationHistory},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, c := newDelegationTestContext(t, http.MethodPost,
				"/api/v1/admin/delegated-operations/authorizations", `{}`)
			c.Params = gin.Params{{Key: "store_id", Value: "2685914682"}}
			tc.invoke(c)
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("HTTP 應為 401，實際 %d（body=%s）", w.Code, w.Body.String())
			}
			code, _ := decodeDelegationEnvelope(t, w.Body.Bytes())
			if code != bizcode.DelegationAdminSessionRequired {
				t.Fatalf("業務碼應為 9261，實際 %d", code)
			}
		})
	}
}

func TestGrantDelegationAuthorization_BodyValidation(t *testing.T) {
	cases := []struct {
		name       string
		key        string
		body       string
		wantStatus int
		wantCode   int32
	}{
		{"缺 Idempotency-Key", "", validGrantBody(""), http.StatusBadRequest, bizcode.DelegationInvalidCommand},
		{"Idempotency-Key 太短", "abc", validGrantBody(""), http.StatusBadRequest, bizcode.DelegationInvalidCommand},
		{
			"未知欄位不得被靜默忽略（effectiveUntil 拼錯＝永久授權）",
			authorizationIdempotencyKey,
			validGrantBody(`,"effectiveUnitl":"2026-12-31T23:59:59Z"`),
			http.StatusBadRequest, bizcode.DelegationInvalidCommand,
		},
		{
			"storeId 含斜線",
			authorizationIdempotencyKey,
			`{"storeId":"268/914","source":"contract","sourceReference":"HK-2026-0031","grantedCapabilities":["products.read"],"operationReason":"x1"}`,
			http.StatusBadRequest, bizcode.DelegationInvalidCommand,
		},
		{
			"source 不在三值內",
			authorizationIdempotencyKey,
			`{"storeId":"2685914682","source":"verbal","sourceReference":"HK-2026-0031","grantedCapabilities":["products.read"],"operationReason":"x1"}`,
			http.StatusBadRequest, bizcode.DelegationInvalidCommand,
		},
		{
			"sourceReference 沒有數字（＝說明文字而不是依據編號）",
			authorizationIdempotencyKey,
			`{"storeId":"2685914682","source":"contract","sourceReference":"seller asked","grantedCapabilities":["products.read"],"operationReason":"x1"}`,
			http.StatusBadRequest, bizcode.DelegationInvalidCommand,
		},
		{
			"sourceReference 太短",
			authorizationIdempotencyKey,
			`{"storeId":"2685914682","source":"contract","sourceReference":"12","grantedCapabilities":["products.read"],"operationReason":"x1"}`,
			http.StatusBadRequest, bizcode.DelegationInvalidCommand,
		},
		{
			"grantedCapabilities 空陣列",
			authorizationIdempotencyKey,
			`{"storeId":"2685914682","source":"contract","sourceReference":"HK-2026-0031","grantedCapabilities":[],"operationReason":"x1"}`,
			http.StatusBadRequest, bizcode.DelegationInvalidCommand,
		},
		{
			"grantedCapabilities 有未知 token",
			authorizationIdempotencyKey,
			`{"storeId":"2685914682","source":"contract","sourceReference":"HK-2026-0031","grantedCapabilities":["orders.write"],"operationReason":"x1"}`,
			http.StatusBadRequest, bizcode.DelegationInvalidCommand,
		},
		{
			"grantedCapabilities 重複",
			authorizationIdempotencyKey,
			`{"storeId":"2685914682","source":"contract","sourceReference":"HK-2026-0031","grantedCapabilities":["products.read","products.read"],"operationReason":"x1"}`,
			http.StatusBadRequest, bizcode.DelegationInvalidCommand,
		},
		{
			"依賴不齊 → 9287 而不是 9260（前端要據此自動補上缺的那幾項）",
			authorizationIdempotencyKey,
			`{"storeId":"2685914682","source":"contract","sourceReference":"HK-2026-0031","grantedCapabilities":["products.write"],"operationReason":"x1"}`,
			http.StatusBadRequest, bizcode.DelegationCapabilityDependencyIncomplete,
		},
		{
			"依賴不齊（publish 缺兩項）",
			authorizationIdempotencyKey,
			`{"storeId":"2685914682","source":"contract","sourceReference":"HK-2026-0031","grantedCapabilities":["posts.publish"],"operationReason":"x1"}`,
			http.StatusBadRequest, bizcode.DelegationCapabilityDependencyIncomplete,
		},
		{
			"effectiveUntil 不是 ISO 8601 UTC 秒精度",
			authorizationIdempotencyKey,
			validGrantBody(`,"effectiveUntil":"2026-12-31"`),
			http.StatusBadRequest, bizcode.DelegationInvalidCommand,
		},
		{
			"effectiveUntil 帶時區偏移（非 Z）",
			authorizationIdempotencyKey,
			validGrantBody(`,"effectiveUntil":"2026-12-31T23:59:59+08:00"`),
			http.StatusBadRequest, bizcode.DelegationInvalidCommand,
		},
		{
			"operationReason 只有空白",
			authorizationIdempotencyKey,
			`{"storeId":"2685914682","source":"contract","sourceReference":"HK-2026-0031","grantedCapabilities":["products.read"],"operationReason":"   "}`,
			http.StatusBadRequest, bizcode.DelegationInvalidCommand,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, c := newDelegationTestContext(t, http.MethodPost,
				"/api/v1/admin/delegated-operations/authorizations", tc.body)
			c.Set("accountId", int64(2701338845))
			if tc.key != "" {
				c.Request.Header.Set("Idempotency-Key", tc.key)
			}
			stub := &authorizationStub{}
			newAuthorizationHolder(stub).GrantDelegationAuthorization(c)

			if w.Code != tc.wantStatus {
				t.Fatalf("HTTP 應為 %d，實際 %d（body=%s）", tc.wantStatus, w.Code, w.Body.String())
			}
			code, _ := decodeDelegationEnvelope(t, w.Body.Bytes())
			if code != tc.wantCode {
				t.Fatalf("業務碼應為 %d，實際 %d", tc.wantCode, code)
			}
			if len(stub.grants) != 0 {
				t.Fatalf("驗證失敗的請求仍被送往 delegation 模組：%v", stub.grants[0])
			}
		})
	}
}

func TestGrantDelegationAuthorization_DependencyMessageNamesMissing(t *testing.T) {
	w, c := newDelegationTestContext(t, http.MethodPost,
		"/api/v1/admin/delegated-operations/authorizations",
		`{"storeId":"2685914682","source":"contract","sourceReference":"HK-2026-0031","grantedCapabilities":["products.publish"],"operationReason":"x1"}`)
	c.Set("accountId", int64(2701338845))
	c.Request.Header.Set("Idempotency-Key", authorizationIdempotencyKey)
	newAuthorizationHolder(&authorizationStub{}).GrantDelegationAuthorization(c)

	body := w.Body.String()
	if !strings.Contains(body, "products.read") || !strings.Contains(body, "products.write") {
		t.Fatalf("9287 的訊息未指名缺少的能力：%s", body)
	}
}

func TestGrantDelegationAuthorization_ForwardsAndProjects(t *testing.T) {
	stub := &authorizationStub{}
	w, c := newDelegationTestContext(t, http.MethodPost,
		"/api/v1/admin/delegated-operations/authorizations",
		validGrantBody(`,"effectiveUntil":"2026-12-31T23:59:59Z"`))
	c.Set("accountId", int64(2701338845))
	c.Request.Header.Set("Idempotency-Key", authorizationIdempotencyKey)
	newAuthorizationHolder(stub).GrantDelegationAuthorization(c)

	if w.Code != http.StatusOK {
		t.Fatalf("HTTP 應為 200，實際 %d（body=%s）", w.Code, w.Body.String())
	}
	if len(stub.grants) != 1 {
		t.Fatalf("應恰好呼叫一次 GrantDelegationAuthorization，實際 %d 次", len(stub.grants))
	}
	got := stub.grants[0]
	if got.GetActorAdminId() != "2701338845" {
		t.Errorf("actorAdminId = %q，必須是 ADM session 解析出的管理員", got.GetActorAdminId())
	}
	if got.GetTargetStoreId() != "2685914682" || got.GetSource() != "contract" ||
		got.GetSourceReference() != "HK-CONTRACT-2026-0031" || got.GetOperationReason() != "依合約開通商品代管" {
		t.Errorf("授權欄位未逐欄傳遞：%+v", got)
	}
	if got.GetIdempotencyKey() != authorizationIdempotencyKey {
		t.Errorf("冪等鍵未傳遞：%q", got.GetIdempotencyKey())
	}
	if got.EffectiveUntil == nil || got.GetEffectiveUntil() != "2026-12-31T23:59:59Z" {
		t.Errorf("effectiveUntil 未傳遞：%v", got.EffectiveUntil)
	}

	_, data := decodeDelegationEnvelope(t, w.Body.Bytes())
	if keys := delegationJSONKeys(t, data); strings.Join(keys, ",") != "authorization,outcome" {
		t.Fatalf("開通回應必須恰兩欄，實際 keys=%v", keys)
	}
}

func TestGrantDelegationAuthorization_AbsentEffectiveUntilStaysUnset(t *testing.T) {
	stub := &authorizationStub{}
	w, c := newDelegationTestContext(t, http.MethodPost,
		"/api/v1/admin/delegated-operations/authorizations", validGrantBody(""))
	c.Set("accountId", int64(2701338845))
	c.Request.Header.Set("Idempotency-Key", authorizationIdempotencyKey)
	newAuthorizationHolder(stub).GrantDelegationAuthorization(c)

	if w.Code != http.StatusOK {
		t.Fatalf("HTTP 應為 200，實際 %d（body=%s）", w.Code, w.Body.String())
	}
	if stub.grants[0].EffectiveUntil != nil {
		t.Fatalf("未送 effectiveUntil 時必須維持未設定，實際 %q", stub.grants[0].GetEffectiveUntil())
	}
}

func TestGetDelegationAuthorization_LookupShape(t *testing.T) {
	w, c := newDelegationTestContext(t, http.MethodGet,
		"/api/v1/admin/delegated-operations/authorizations/2685914682", "")
	c.Set("accountId", int64(2701338845))
	c.Params = gin.Params{{Key: "store_id", Value: "2685914682"}}
	newAuthorizationHolder(&authorizationStub{}).GetDelegationAuthorization(c)

	if w.Code != http.StatusOK {
		t.Fatalf("HTTP 應為 200，實際 %d（body=%s）", w.Code, w.Body.String())
	}
	_, data := decodeDelegationEnvelope(t, w.Body.Bytes())
	if keys := delegationJSONKeys(t, data); strings.Join(keys, ",") != "activeSessionCount,authorization,exists" {
		t.Fatalf("單店詳情欄位集合漂移，實際 keys=%v", keys)
	}
	if !strings.Contains(string(data), `"activeSessionCount":"2"`) {
		t.Fatalf("activeSessionCount 未下發（撤回二次確認的唯一來源）：%s", data)
	}
}

func TestGetDelegationAuthorization_NotGrantedIsNotAnError(t *testing.T) {
	w, c := newDelegationTestContext(t, http.MethodGet,
		"/api/v1/admin/delegated-operations/authorizations/2685914682", "")
	c.Set("accountId", int64(2701338845))
	c.Params = gin.Params{{Key: "store_id", Value: "2685914682"}}
	h := &Holder{Account: grpcclient.NewAccountDelegationClientForTest(&emptyLookupStub{})}
	h.GetDelegationAuthorization(c)

	if w.Code != http.StatusOK {
		t.Fatalf("查無授權列必須回 200（用 404 會與『上游掛了』混淆），實際 %d", w.Code)
	}
	_, data := decodeDelegationEnvelope(t, w.Body.Bytes())
	if !strings.Contains(string(data), `"exists":false`) || !strings.Contains(string(data), `"authorization":null`) {
		t.Fatalf("exists=false 時 authorization 必須是 null 且欄位仍在：%s", data)
	}
	if !strings.Contains(string(data), `"activeSessionCount":"0"`) {
		t.Fatalf("計數欄缺席時必須補 \"0\"（空字串會讓前端算出 NaN）：%s", data)
	}
}

type emptyLookupStub struct {
	accountpb.DelegationServiceClient
}

func (s *emptyLookupStub) GetDelegationAuthorization(ctx context.Context, in *accountpb.GetDelegationAuthorizationRequest, opts ...grpc.CallOption) (*accountpb.GetDelegationAuthorizationResponse, error) {
	return &accountpb.GetDelegationAuthorizationResponse{
		Code: 0,
		Data: &accountpb.GetDelegationAuthorizationData{Exists: false},
	}, nil
}

func TestListDelegationAuthorizations_QueryValidation(t *testing.T) {
	cases := []struct {
		name  string
		query string
	}{
		{"status 不在二分值域內", "?status=revoked"},
		{"status 多值", "?status=effective,ineffective"},
		{"page 為 0", "?page=0"},
		{"page_size 越界（不靜默夾值）", "?page_size=51"},
		{"store_id 含反斜線", `?store_id=268\914`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, c := newDelegationTestContext(t, http.MethodGet,
				"/api/v1/admin/delegated-operations/authorizations"+tc.query, "")
			c.Set("accountId", int64(2701338845))
			stub := &authorizationStub{}
			newAuthorizationHolder(stub).ListDelegationAuthorizations(c)

			if w.Code != http.StatusBadRequest {
				t.Fatalf("HTTP 應為 400，實際 %d（body=%s）", w.Code, w.Body.String())
			}
			code, _ := decodeDelegationEnvelope(t, w.Body.Bytes())
			if code != bizcode.DelegationInvalidCommand {
				t.Fatalf("業務碼應為 9260，實際 %d", code)
			}
			if len(stub.lists) != 0 {
				t.Fatal("驗證失敗的查詢仍被送往 delegation 模組")
			}
		})
	}
}

func TestListDelegationAuthorizations_PageEnvelope(t *testing.T) {
	for _, tc := range []struct {
		name   string
		invoke func(h *Holder, c *gin.Context)
	}{
		{"授權列表", func(h *Holder, c *gin.Context) { h.ListDelegationAuthorizations(c) }},
		{"授權歷程", func(h *Holder, c *gin.Context) { h.ListDelegationAuthorizationHistory(c) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, c := newDelegationTestContext(t, http.MethodGet,
				"/api/v1/admin/delegated-operations/authorizations", "")
			c.Set("accountId", int64(2701338845))
			c.Params = gin.Params{{Key: "store_id", Value: "2685914682"}}
			tc.invoke(newAuthorizationHolder(&authorizationStub{}), c)

			if w.Code != http.StatusOK {
				t.Fatalf("HTTP 應為 200，實際 %d（body=%s）", w.Code, w.Body.String())
			}
			_, data := decodeDelegationEnvelope(t, w.Body.Bytes())
			if keys := delegationJSONKeys(t, data); strings.Join(keys, ",") != "page,pageSize,records,total" {
				t.Fatalf("分頁 data 必須恰為 records/total/page/pageSize，實際 keys=%v", keys)
			}
		})
	}
}

func TestListDelegationAuthorizations_ForwardsFilters(t *testing.T) {
	stub := &authorizationStub{}
	_, c := newDelegationTestContext(t, http.MethodGet,
		"/api/v1/admin/delegated-operations/authorizations?status=ineffective&store_id=2685914682&page=2&page_size=5", "")
	c.Set("accountId", int64(2701338845))
	newAuthorizationHolder(stub).ListDelegationAuthorizations(c)

	if len(stub.lists) != 1 {
		t.Fatalf("應恰好呼叫一次列表，實際 %d 次", len(stub.lists))
	}
	got := stub.lists[0]
	if got.GetStatus() != "ineffective" || got.GetTargetStoreId() != "2685914682" ||
		got.GetPage() != "2" || got.GetPageSize() != "5" {
		t.Fatalf("篩選與分頁未逐欄傳遞：%+v", got)
	}
}

func TestUpdateAndRevokeDelegationAuthorization_Validation(t *testing.T) {
	t.Run("update 的 storeId 走 path，格式錯即 9260", func(t *testing.T) {
		w, c := newDelegationTestContext(t, http.MethodPut,
			"/api/v1/admin/delegated-operations/authorizations/x", `{}`)
		c.Set("accountId", int64(2701338845))
		c.Params = gin.Params{{Key: "store_id", Value: "268/914"}}
		c.Request.Header.Set("Idempotency-Key", authorizationIdempotencyKey)
		stub := &authorizationStub{}
		newAuthorizationHolder(stub).UpdateDelegationAuthorization(c)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("HTTP 應為 400，實際 %d", w.Code)
		}
		if len(stub.updates) != 0 {
			t.Fatal("驗證失敗的請求仍被送往 delegation 模組")
		}
	})

	t.Run("update 同樣強制依賴閉包（9287）", func(t *testing.T) {
		w, c := newDelegationTestContext(t, http.MethodPut,
			"/api/v1/admin/delegated-operations/authorizations/2685914682",
			`{"source":"ticket","sourceReference":"HK-2026-0031","grantedCapabilities":["posts.write"],"operationReason":"縮小範圍"}`)
		c.Set("accountId", int64(2701338845))
		c.Params = gin.Params{{Key: "store_id", Value: "2685914682"}}
		c.Request.Header.Set("Idempotency-Key", authorizationIdempotencyKey)
		newAuthorizationHolder(&authorizationStub{}).UpdateDelegationAuthorization(c)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("HTTP 應為 400，實際 %d（body=%s）", w.Code, w.Body.String())
		}
		code, _ := decodeDelegationEnvelope(t, w.Body.Bytes())
		if code != bizcode.DelegationCapabilityDependencyIncomplete {
			t.Fatalf("業務碼應為 9287，實際 %d", code)
		}
	})

	t.Run("revoke 缺理由即 9260（撤回三欄同生同滅）", func(t *testing.T) {
		w, c := newDelegationTestContext(t, http.MethodPost,
			"/api/v1/admin/delegated-operations/authorizations/2685914682/revoke", `{"revokeReason":"   "}`)
		c.Set("accountId", int64(2701338845))
		c.Params = gin.Params{{Key: "store_id", Value: "2685914682"}}
		c.Request.Header.Set("Idempotency-Key", authorizationIdempotencyKey)
		stub := &authorizationStub{}
		newAuthorizationHolder(stub).RevokeDelegationAuthorization(c)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("HTTP 應為 400，實際 %d", w.Code)
		}
		code, _ := decodeDelegationEnvelope(t, w.Body.Bytes())
		if code != bizcode.DelegationInvalidCommand {
			t.Fatalf("業務碼應為 9260，實際 %d", code)
		}
		if len(stub.revokes) != 0 {
			t.Fatal("驗證失敗的撤回仍被送往 delegation 模組")
		}
	})

	t.Run("revoke 缺 Idempotency-Key 即 9260", func(t *testing.T) {
		w, c := newDelegationTestContext(t, http.MethodPost,
			"/api/v1/admin/delegated-operations/authorizations/2685914682/revoke", `{"revokeReason":"合約終止"}`)
		c.Set("accountId", int64(2701338845))
		c.Params = gin.Params{{Key: "store_id", Value: "2685914682"}}
		newAuthorizationHolder(&authorizationStub{}).RevokeDelegationAuthorization(c)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("HTTP 應為 400，實際 %d", w.Code)
		}
	})

	t.Run("revoke happy path 的回應恰三欄", func(t *testing.T) {
		w, c := newDelegationTestContext(t, http.MethodPost,
			"/api/v1/admin/delegated-operations/authorizations/2685914682/revoke", `{"revokeReason":"合約終止"}`)
		c.Set("accountId", int64(2701338845))
		c.Params = gin.Params{{Key: "store_id", Value: "2685914682"}}
		c.Request.Header.Set("Idempotency-Key", authorizationIdempotencyKey)
		stub := &authorizationStub{}
		newAuthorizationHolder(stub).RevokeDelegationAuthorization(c)

		if w.Code != http.StatusOK {
			t.Fatalf("HTTP 應為 200，實際 %d（body=%s）", w.Code, w.Body.String())
		}
		_, data := decodeDelegationEnvelope(t, w.Body.Bytes())
		if keys := delegationJSONKeys(t, data); strings.Join(keys, ",") != "alreadyRevoked,authorization,revokedSessionIds" {
			t.Fatalf("撤回回應欄位集合漂移，實際 keys=%v", keys)
		}
		if !strings.Contains(string(data), `"revokedSessionIds":[]`) {
			t.Fatalf("revokedSessionIds 必須是 []，實際 %s", data)
		}
		if stub.revokes[0].GetRevokeReason() != "合約終止" {
			t.Fatalf("撤回理由未傳遞：%q", stub.revokes[0].GetRevokeReason())
		}
	})
}

func TestDelegationCapabilityCatalogIsAdminOnlyByDesign(t *testing.T) {
	h := &Holder{}

	w, c := newDelegationTestContext(t, http.MethodGet,
		"/api/v1/admin/delegated-operations/capabilities", "")
	c.Set("accountId", int64(2661027599))
	h.ListDelegationCapabilities(c)

	if w.Code != http.StatusOK {
		t.Fatalf("有 admin 身分即應回 200，實際 %d（body=%s）", w.Code, w.Body.String())
	}
	code, _ := decodeDelegationEnvelope(t, w.Body.Bytes())
	if code != 0 {
		t.Fatalf("業務碼應為 0，實際 %d —— 若這裡變成 9288，表示有人把 allowlist 閘門加了上去；"+
			"那是契約變更，請先讀本測試上方的三個理由", code)
	}
}
