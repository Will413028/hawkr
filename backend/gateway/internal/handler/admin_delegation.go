package handler

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/Will413028/hawkr/gateway/internal/authz"
	"github.com/Will413028/hawkr/gateway/internal/middleware"
	"github.com/Will413028/hawkr/gateway/internal/response"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	pkglogger "github.com/Will413028/hawkr/go-pkg/logger"
	accountpb "github.com/Will413028/hawkr/go-pkg/proto/account"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	grpcstatus "google.golang.org/grpc/status"
)

const (
	HeaderOperationCredential = "X-HK-Operation-Session"
	headerIdempotencyKey      = "Idempotency-Key"
)

var (
	delegationIdempotencyKeyRE = middleware.IdempotencyKeyPattern
	delegationSessionIDRE      = regexp.MustCompile(`^\d{1,19}$`)
	delegationHandoffCodeRE    = regexp.MustCompile(`^dhof_[A-Za-z0-9_-]{43}$`)
)

type DelegationTargetData struct {
	StoreID string `json:"storeId"`

	SellerAccountID string `json:"sellerAccountId"`
	StoreName       string `json:"storeName"`
}

type DelegationActorData struct {
	AdminID     string `json:"adminId"`
	DisplayName string `json:"displayName"`
}

type DelegationReasonData struct {
	Code                  string `json:"code"`
	Label                 string `json:"label"`
	CaseReferenceRequired bool   `json:"caseReferenceRequired"`
}

type DelegationReasonOptionData struct {
	Code                  string `json:"code"`
	Label                 string `json:"label"`
	CaseReferenceRequired bool   `json:"caseReferenceRequired"`
}

type DelegationPreflightData struct {
	Allowed       bool                         `json:"allowed"`
	Target        DelegationTargetData         `json:"target"`
	Actor         DelegationActorData          `json:"actor"`
	ReasonOptions []DelegationReasonOptionData `json:"reasonOptions"`
	Capabilities  []string                     `json:"capabilities"`

	TTLSeconds int32 `json:"ttlSeconds"`

	IdleSeconds int32 `json:"idleSeconds"`

	CaseReferenceRequired bool `json:"caseReferenceRequired"`

	DeniedCode  int32  `json:"deniedCode,omitempty"`
	DeniedLabel string `json:"deniedLabel,omitempty"`
}

type DelegationSessionData struct {
	SessionID   string               `json:"sessionId"`
	DisplayCode string               `json:"displayCode"`
	Target      DelegationTargetData `json:"target"`
	Actor       DelegationActorData  `json:"actor"`
	Reason      DelegationReasonData `json:"reason"`

	CaseReference *string  `json:"caseReference"`
	Capabilities  []string `json:"capabilities"`
	IssuedAt      string   `json:"issuedAt"`
	ExpiresAt     string   `json:"expiresAt"`

	Status string `json:"status"`

	Revision int64 `json:"revision"`
}

type DelegationCreateData struct {
	HandoffCode string                `json:"handoffCode,omitempty"`
	Session     DelegationSessionData `json:"session"`
}

type DelegationEndData struct {
	Ended bool `json:"ended"`
}

type DelegationRevokeData struct {
	SessionID string `json:"sessionId"`
	Status    string `json:"status"`
	Revision  int64  `json:"revision"`

	RevokedAt string `json:"revokedAt"`
}

type DelegationRedeemData struct {
	OperationCredential string                `json:"operationCredential"`
	Session             DelegationSessionData `json:"session"`
}

type CreateDelegatedOperationRequest struct {
	StoreID    string `json:"storeId"`
	ReasonCode string `json:"reasonCode"`

	CaseReference json.RawMessage `json:"caseReference"`
	Capabilities  []string        `json:"capabilities"`

	TTLSeconds *int32 `json:"ttlSeconds"`
}

type RevokeDelegatedOperationRequest struct {
	RevokeReason string `json:"revokeReason"`
}

type RedeemDelegationHandoffRequest struct {
	HandoffCode string `json:"handoffCode"`
}

func delegationLocalMessage(code int32) string {
	switch code {
	case bizcode.DelegationInvalidCommand:
		return "代行請求參數不正確"
	case bizcode.DelegationAdminSessionRequired:
		return "管理員登入已失效，請重新登入"
	case bizcode.DelegationCredentialInvalid:
		return "代行憑證無效，請重新建立工作階段"
	case bizcode.DelegationSessionNotFound:
		return "找不到指定的代行工作階段"
	case bizcode.DelegationHandoffInvalid:
		return "此代行連結已失效，請回管理後台重新開始"
	case bizcode.DelegationUpstreamUnavailable:
		return "代行營運服務暫時無法使用，請稍後再試"
	default:
		return "代行請求遭拒"
	}
}

func delegationDeny(c *gin.Context, code int32, detail string) {
	msg := detail
	if msg == "" {
		msg = delegationLocalMessage(code)
	}
	response.BizStatus(c, code, msg)
}

func delegationUpstreamDeny(c *gin.Context, code int32, msg string) {
	if msg == "" {
		msg = delegationLocalMessage(code)
	}
	response.BizStatus(c, code, msg)
}

var delegationBizPrefixRE = regexp.MustCompile(`^\[(\d+)\]\s*(.*)$`)

func delegationGrpcFailure(c *gin.Context, event string, err error) {
	if st, ok := grpcstatus.FromError(err); ok {
		if m := delegationBizPrefixRE.FindStringSubmatch(st.Message()); m != nil {
			if code, convErr := strconv.ParseInt(m[1], 10, 32); convErr == nil && code > 0 {
				response.BizStatus(c, int32(code), m[2])
				return
			}
		}
	}
	delegationUpstreamFailure(c, event, err)
}

func delegationUpstreamFailure(c *gin.Context, event string, err error) {
	if err != nil {
		pkglogger.Info(c.Request.Context(), event, zap.Error(err))
	} else {
		pkglogger.Info(c.Request.Context(), event)
	}
	response.BizStatus(c, bizcode.DelegationUpstreamUnavailable,
		delegationLocalMessage(bizcode.DelegationUpstreamUnavailable))
}

func delegationAdminID(c *gin.Context) (int64, bool) {
	id, ok := getAccountID(c)
	if !ok || id <= 0 {
		delegationDeny(c, bizcode.DelegationAdminSessionRequired, "")
		return 0, false
	}
	return id, true
}

func delegationCredential(c *gin.Context) string {
	v := c.GetHeader(HeaderOperationCredential)
	c.Request.Header.Del(HeaderOperationCredential)
	return v
}

func delegationIdempotencyKey(c *gin.Context) (string, bool) {
	key := c.GetHeader(headerIdempotencyKey)
	if !delegationIdempotencyKeyRE.MatchString(key) {
		delegationDeny(c, bizcode.DelegationInvalidCommand, "Idempotency-Key 格式不正確")
		return "", false
	}
	return key, true
}

func hasControlChar(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func isDelegationOpaqueID(v string) bool {
	if v == "" || len([]rune(v)) > 128 {
		return false
	}
	if strings.TrimSpace(v) != v || hasControlChar(v) {
		return false
	}
	return !strings.ContainsAny(v, `/\`)
}

func parseDelegationCaseReference(raw json.RawMessage) (*string, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, false
	}
	if string(trimmed) == "null" {
		return nil, true
	}
	var v string
	if err := json.Unmarshal(trimmed, &v); err != nil {
		return nil, false
	}
	n := len([]rune(v))
	if n < 4 || n > 200 || strings.TrimSpace(v) != v || hasControlChar(v) {
		return nil, false
	}
	if !strings.ContainsAny(v, "0123456789") {
		return nil, false
	}
	return &v, true
}

func validateDelegationCapabilities(caps []string) bool {
	if len(caps) == 0 {
		return false
	}
	seen := make(map[string]struct{}, len(caps))
	for _, cap := range caps {
		if _, dup := seen[cap]; dup {
			return false
		}
		seen[cap] = struct{}{}
		if !authz.IsKnownAdmin(authz.AdminCapability(cap)) {
			return false
		}
	}
	return true
}

func toDelegationSessionData(s *accountpb.OperationSessionSummary) DelegationSessionData {
	caps := s.GetCapabilities()
	if caps == nil {
		caps = []string{}
	}
	out := DelegationSessionData{
		SessionID:   s.GetSessionId(),
		DisplayCode: s.GetDisplayCode(),
		Target: DelegationTargetData{
			StoreID:         s.GetTarget().GetStoreId(),
			SellerAccountID: s.GetTarget().GetSellerAccountId(),
			StoreName:       s.GetTarget().GetStoreName(),
		},
		Actor: DelegationActorData{
			AdminID:     s.GetActor().GetAdminId(),
			DisplayName: s.GetActor().GetDisplayName(),
		},
		Reason: DelegationReasonData{
			Code:                  s.GetReason().GetCode(),
			Label:                 s.GetReason().GetLabel(),
			CaseReferenceRequired: s.GetReason().GetCaseReferenceRequired(),
		},
		Capabilities: caps,
		IssuedAt:     s.GetIssuedAt(),
		ExpiresAt:    s.GetExpiresAt(),
		Status:       s.GetStatus(),
		Revision:     s.GetRevision(),
	}
	if s.CaseReference != nil {
		v := s.GetCaseReference()
		out.CaseReference = &v
	}
	return out
}

// @Summary      代行營運 preflight
// @Description  判定目前登入的管理員此刻能否對指定店家開始代行，並回傳可用能力、事由選項與 TTL／閒置窗口。唯讀且可安全重複呼叫：入口每 30 秒重抓、視窗 focus 重抓、每次建立前再抓一次，因此不寫入任何資料、不產生稽核列、不消耗冪等額度。被拒絕時仍回 200 並帶 allowed=false ＋ deniedCode。
// @Tags         代行營運 (Delegated Operations)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        store_id  path  string  true  "目標店家 store_id"
// @Success      200  {object}  object{code=int,message=string,data=handler.DelegationPreflightData}
// @Failure      400  {object}  object{code=int,message=string,traceId=string}
// @Failure      401  {object}  object{code=int,message=string,traceId=string}
// @Failure      424  {object}  object{code=int,message=string,traceId=string}
// @Router       /admin/sellers/{store_id}/delegated-operation/preflight [get]
func (h *Holder) GetDelegatedOperationPreflight(c *gin.Context) {
	adminID, ok := delegationAdminID(c)
	if !ok {
		return
	}
	storeID := c.Param("store_id")
	if !isDelegationOpaqueID(storeID) {
		delegationDeny(c, bizcode.DelegationInvalidCommand, "storeId 格式不正確")
		return
	}

	resp, err := h.Account.DelegationPreflight(c.Request.Context(), &accountpb.PreflightRequest{
		ActorAdminId:  strconv.FormatInt(adminID, 10),
		TargetStoreId: storeID,
		UserAgent:     c.Request.UserAgent(),
	}, h.Delegation.GrpcDeadlinePreflightMs)
	if err != nil {
		delegationGrpcFailure(c, "代行 preflight 失敗", err)
		return
	}
	if resp.GetCode() != 0 {
		delegationUpstreamDeny(c, resp.GetCode(), resp.GetMessage())
		return
	}
	data := resp.GetData()
	if data == nil {
		delegationUpstreamFailure(c, "代行 preflight 回應缺少 data", nil)
		return
	}
	if !data.GetAllowed() && data.GetDeniedCode() == 0 {
		delegationUpstreamFailure(c, "代行 preflight 拒絕但未帶 deniedCode", nil)
		return
	}

	opts := make([]DelegationReasonOptionData, 0, len(data.GetReasonOptions()))
	for _, o := range data.GetReasonOptions() {
		opts = append(opts, DelegationReasonOptionData{
			Code:                  o.GetCode(),
			Label:                 o.GetLabel(),
			CaseReferenceRequired: o.GetCaseReferenceRequired(),
		})
	}
	caps := data.GetCapabilities()
	if caps == nil {
		caps = []string{}
	}

	response.OK(c, DelegationPreflightData{
		Allowed: data.GetAllowed(),
		Target: DelegationTargetData{
			StoreID:         data.GetTarget().GetStoreId(),
			SellerAccountID: data.GetTarget().GetSellerAccountId(),
			StoreName:       data.GetTarget().GetStoreName(),
		},
		Actor: DelegationActorData{
			AdminID:     data.GetActor().GetAdminId(),
			DisplayName: data.GetActor().GetDisplayName(),
		},
		ReasonOptions:         opts,
		Capabilities:          caps,
		TTLSeconds:            data.GetTtlSeconds(),
		IdleSeconds:           data.GetIdleSeconds(),
		CaseReferenceRequired: data.GetCaseReferenceRequired(),
		DeniedCode:            data.GetDeniedCode(),
		DeniedLabel:           data.GetDeniedLabel(),
	})
}

// @Summary      建立代行營運工作階段
// @Description  建立短效代行工作階段，回傳一次性 handoff code 與工作階段摘要；operation credential 只在兌換時核發。capabilities 由伺服端重新評估（任一項未被核發即 9262，不靜默剔除）；ttlSeconds 由伺服端封頂。同一把 Idempotency-Key 重放回同一個工作階段；兌換前改簽 handoffCode，兌換後不再回 code。
// @Tags         代行營運 (Delegated Operations)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        Idempotency-Key  header  string                                  true  "冪等鍵，格式 ^[A-Za-z0-9._:-]{8,128}$"
// @Param        request          body    handler.CreateDelegatedOperationRequest  true  "建立參數（caseReference 必須顯式提供，無案件編號時送 null）"
// @Success      200  {object}  object{code=int,message=string,data=handler.DelegationCreateData}
// @Failure      400  {object}  object{code=int,message=string,traceId=string}
// @Failure      401  {object}  object{code=int,message=string,traceId=string}
// @Failure      403  {object}  object{code=int,message=string,traceId=string}
// @Failure      404  {object}  object{code=int,message=string,traceId=string}
// @Failure      409  {object}  object{code=int,message=string,traceId=string}
// @Failure      422  {object}  object{code=int,message=string,traceId=string}
// @Failure      424  {object}  object{code=int,message=string,traceId=string}
// @Router       /admin/delegated-operations [post]
func (h *Holder) CreateDelegatedOperation(c *gin.Context) {
	adminID, ok := delegationAdminID(c)
	if !ok {
		return
	}
	idempotencyKey, ok := delegationIdempotencyKey(c)
	if !ok {
		return
	}

	var req CreateDelegatedOperationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		delegationDeny(c, bizcode.DelegationInvalidCommand, "request body 格式不正確")
		return
	}
	if !isDelegationOpaqueID(req.StoreID) {
		delegationDeny(c, bizcode.DelegationInvalidCommand, "storeId 格式不正確")
		return
	}
	if req.ReasonCode == "" {
		delegationDeny(c, bizcode.DelegationInvalidCommand, "reasonCode 必填")
		return
	}
	caseReference, valid := parseDelegationCaseReference(req.CaseReference)
	if !valid {
		delegationDeny(c, bizcode.DelegationInvalidCommand,
			"caseReference 必須顯式提供：4–200 字且至少含一個數字，無案件編號時送 null")
		return
	}
	if !validateDelegationCapabilities(req.Capabilities) {
		delegationDeny(c, bizcode.DelegationInvalidCommand, "capabilities 必須非空、不重複且為已知能力")
		return
	}
	{
		typed := make([]authz.AdminCapability, 0, len(req.Capabilities))
		for _, v := range req.Capabilities {
			typed = append(typed, authz.AdminCapability(v))
		}
		if missing := authz.MissingAdminCapabilityDependencies(typed); len(missing) > 0 {
			names := make([]string, 0, len(missing))
			for _, m := range missing {
				names = append(names, string(m))
			}
			delegationDeny(c, bizcode.DelegationCapabilityDependencyIncomplete,
				"代行能力組合不完整：選擇編輯或發布時必須同時包含對應的檢視權限（缺少 "+strings.Join(names, "、")+"）")
			return
		}
	}
	if req.TTLSeconds == nil || *req.TTLSeconds < 1 || *req.TTLSeconds > 1800 {
		delegationDeny(c, bizcode.DelegationInvalidCommand, "ttlSeconds 必須為 1–1800 的整數")
		return
	}

	grpcReq := &accountpb.CreateSessionRequest{
		ActorAdminId:          strconv.FormatInt(adminID, 10),
		TargetStoreId:         req.StoreID,
		ReasonCode:            req.ReasonCode,
		RequestedCapabilities: req.Capabilities,
		RequestedTtlSeconds:   *req.TTLSeconds,
		IdempotencyKey:        idempotencyKey,
		RequestId:             c.GetString("request_id"),
		CorrelationId:         c.GetString("trace_id"),
		UserAgent:             c.Request.UserAgent(),
	}
	if caseReference != nil {
		grpcReq.CaseReference = caseReference
	}

	resp, err := h.Account.CreateDelegationSession(c.Request.Context(), grpcReq, h.Delegation.GrpcDeadlineCreateMs)
	if err != nil {
		delegationGrpcFailure(c, "建立代行工作階段失敗", err)
		return
	}
	if resp.GetCode() != 0 {
		delegationUpstreamDeny(c, resp.GetCode(), resp.GetMessage())
		return
	}
	data := resp.GetData()
	if data == nil || data.GetSession() == nil {
		delegationUpstreamFailure(c, "建立代行工作階段回應不完整", nil)
		return
	}

	response.OK(c, DelegationCreateData{
		HandoffCode: data.GetHandoffCode(),
		Session:     toDelegationSessionData(data.GetSession()),
	})
}

// @Summary      查詢當前代行工作階段
// @Description  由 operation credential 反查工作階段摘要，含終態（status 為 active／expired／revoked 三值之一，hard 到期與閒置逾時共用 expired）。完全唯讀：不 bump revision、不延長 expiresAt、不順延 last_active_at——工作區每 30 秒輪詢一次，把輪詢算成活動閒置逾時就永遠不會觸發。無 query、無 body：目標店家只能由工作階段快照決定。
// @Tags         代行營運 (Delegated Operations)
// @Accept       json
// @Produce      json
// @Param        X-HK-Operation-Session  header  string  true  "operation credential"
// @Success      200  {object}  object{code=int,message=string,data=handler.DelegationSessionData}
// @Failure      401  {object}  object{code=int,message=string,traceId=string}
// @Failure      424  {object}  object{code=int,message=string,traceId=string}
// @Router       /admin/delegated-operations/current [get]
func (h *Holder) GetCurrentDelegatedOperation(c *gin.Context) {
	credential := delegationCredential(c)
	if credential == "" {
		delegationDeny(c, bizcode.DelegationCredentialInvalid, "")
		return
	}

	resp, err := h.Account.GetCurrentDelegationSession(c.Request.Context(), credential, false,
		h.Delegation.GrpcDeadlineCurrentMs)
	if err != nil {
		delegationGrpcFailure(c, "查詢代行工作階段失敗", err)
		return
	}
	if resp.GetCode() != 0 {
		delegationUpstreamDeny(c, resp.GetCode(), resp.GetMessage())
		return
	}
	data := resp.GetData()
	if data == nil {
		delegationDeny(c, bizcode.DelegationCredentialInvalid, "")
		return
	}

	response.OK(c, toDelegationSessionData(data))
}

// @Summary      結束當前代行工作階段
// @Description  結束＝立刻到期（expires_at 收到 now），語意與 expired 一致，不需要任何排程器。冪等：已結束／已到期／已撤銷仍回同樣的 200；credential 無法解析時同樣回 200 {"ended":true}——此時不存在任何以該 credential 進行的代行，而回 401／404 會讓前端判定「結果不明」並把工作區寫入永久封鎖。
// @Tags         代行營運 (Delegated Operations)
// @Accept       json
// @Produce      json
// @Param        X-HK-Operation-Session  header  string  false  "operation credential"
// @Success      200  {object}  object{code=int,message=string,data=handler.DelegationEndData}
// @Failure      424  {object}  object{code=int,message=string,traceId=string}
// @Router       /admin/delegated-operations/current [delete]
func (h *Holder) EndCurrentDelegatedOperation(c *gin.Context) {
	credential := delegationCredential(c)
	if credential == "" {
		response.OK(c, DelegationEndData{Ended: true})
		return
	}

	resp, err := h.Account.EndDelegationSession(c.Request.Context(), credential, c.GetString("request_id"),
		h.Delegation.GrpcDeadlineCreateMs)
	if err != nil {
		delegationUpstreamFailure(c, "結束代行工作階段失敗", err)
		return
	}
	if resp.GetCode() != 0 {
		delegationUpstreamFailure(c, "結束代行工作階段回應非零業務碼", nil)
		return
	}

	response.OK(c, DelegationEndData{Ended: true})
}

// @Summary      撤銷代行工作階段
// @Description  ADM 治理動作（不是代行動作）：由主控台對任一工作階段執行，只需要 ADM session，不接受也不需要 operation credential。撤銷即時生效，下一次查詢與任何代行寫入立即 fail-closed（9271／410）。已到期的工作階段仍可撤銷以留下治理痕跡；冪等重放回第一次撤銷的 revokedAt 與 revision，不再 bump。
// @Tags         代行營運 (Delegated Operations)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        session_id       path    string                                   true  "工作階段 sessionId"
// @Param        Idempotency-Key  header  string                                   true  "冪等鍵，格式 ^[A-Za-z0-9._:-]{8,128}$"
// @Param        request          body    handler.RevokeDelegatedOperationRequest  true  "撤銷理由"
// @Success      200  {object}  object{code=int,message=string,data=handler.DelegationRevokeData}
// @Failure      400  {object}  object{code=int,message=string,traceId=string}
// @Failure      401  {object}  object{code=int,message=string,traceId=string}
// @Failure      409  {object}  object{code=int,message=string,traceId=string}
// @Failure      410  {object}  object{code=int,message=string,traceId=string}
// @Failure      424  {object}  object{code=int,message=string,traceId=string}
// @Router       /admin/delegated-operations/{session_id}/revoke [post]
func (h *Holder) RevokeDelegatedOperation(c *gin.Context) {
	adminID, ok := delegationAdminID(c)
	if !ok {
		return
	}
	sessionID := c.Param("session_id")
	if !delegationSessionIDRE.MatchString(sessionID) {
		delegationDeny(c, bizcode.DelegationSessionNotFound, "")
		return
	}
	idempotencyKey, ok := delegationIdempotencyKey(c)
	if !ok {
		return
	}

	var req RevokeDelegatedOperationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		delegationDeny(c, bizcode.DelegationInvalidCommand, "request body 格式不正確")
		return
	}
	reason := strings.TrimSpace(req.RevokeReason)
	if n := len([]rune(reason)); n < 1 || n > 200 || hasControlChar(reason) {
		delegationDeny(c, bizcode.DelegationInvalidCommand, "revokeReason 必須為 1–200 字")
		return
	}

	resp, err := h.Account.RevokeDelegationSession(c.Request.Context(), &accountpb.RevokeSessionRequest{
		SessionId:      sessionID,
		ActorAdminId:   strconv.FormatInt(adminID, 10),
		RevokeReason:   reason,
		IdempotencyKey: idempotencyKey,
		RequestId:      c.GetString("request_id"),
	}, h.Delegation.GrpcDeadlineCreateMs)
	if err != nil {
		delegationGrpcFailure(c, "撤銷代行工作階段失敗", err)
		return
	}
	if resp.GetCode() != 0 {
		delegationUpstreamDeny(c, resp.GetCode(), resp.GetMessage())
		return
	}
	data := resp.GetData()
	if data == nil {
		delegationUpstreamFailure(c, "撤銷代行工作階段回應缺少 data", nil)
		return
	}

	response.OK(c, DelegationRevokeData{
		SessionID: data.GetSessionId(),
		Status:    data.GetStatus(),
		Revision:  data.GetRevision(),
		RevokedAt: data.GetRevokedAt(),
	})
}

// @Summary      兌換代行交接碼
// @Description  ADM 與代行工作區在兩個不同 host，兩邊的憑證都是 host-only cookie 彼此讀不到，因此跨 host 傳遞的是一把單次、60 秒、與工作階段綁定的兌換碼，credential 本身從不離開伺服器之間的連線。本端點不要 ADM session、也不要 operation credential，授權完全由 code 自己的四道防護承擔。失敗一律 9282／410：不存在、已兌換、逾時、工作階段已不可用四種成因刻意共用同一個碼——分開等於送給攻擊者一支「這把 code 存在嗎」的探測器。
// @Tags         代行營運 (Delegated Operations)
// @Accept       json
// @Produce      json
// @Param        request  body  handler.RedeemDelegationHandoffRequest  true  "handoff code"
// @Success      200  {object}  object{code=int,message=string,data=handler.DelegationRedeemData}
// @Failure      410  {object}  object{code=int,message=string,traceId=string}
// @Failure      424  {object}  object{code=int,message=string,traceId=string}
// @Router       /admin/delegated-operations/handoff/redeem [post]
func (h *Holder) RedeemDelegationHandoff(c *gin.Context) {
	var req RedeemDelegationHandoffRequest
	if err := c.ShouldBindJSON(&req); err != nil || !delegationHandoffCodeRE.MatchString(req.HandoffCode) {
		delegationDeny(c, bizcode.DelegationHandoffInvalid, "")
		return
	}

	resp, err := h.Account.RedeemDelegationHandoff(c.Request.Context(), req.HandoffCode,
		c.GetString("request_id"), h.Delegation.GrpcDeadlineCreateMs)
	if err != nil {
		delegationGrpcFailure(c, "兌換代行交接碼失敗", err)
		return
	}
	if resp.GetCode() != 0 {
		delegationUpstreamDeny(c, resp.GetCode(), resp.GetMessage())
		return
	}
	data := resp.GetData()
	if data == nil || data.GetOperationCredential() == "" || data.GetSession() == nil {
		delegationUpstreamFailure(c, "兌換代行交接碼回應不完整", nil)
		return
	}

	response.OK(c, DelegationRedeemData{
		OperationCredential: data.GetOperationCredential(),
		Session:             toDelegationSessionData(data.GetSession()),
	})
}
