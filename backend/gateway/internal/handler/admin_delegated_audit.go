package handler

import (
	"regexp"
	"strconv"
	"strings"

	gwcodemeta "github.com/Will413028/hawkr/gateway/internal/codemeta"
	"github.com/Will413028/hawkr/gateway/internal/response"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	accountpb "github.com/Will413028/hawkr/go-pkg/proto/account"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type DelegatedAuditActor struct {
	AdminID     string `json:"adminId"`
	DisplayName string `json:"displayName"`
}

type DelegatedAuditTarget struct {
	StoreID         string `json:"storeId"`
	SellerAccountID string `json:"sellerAccountId"`
	StoreName       string `json:"storeName"`
}

type DelegatedChangedField struct {
	Field  string `json:"field"`
	Label  string `json:"label"`
	Before string `json:"before"`
	After  string `json:"after"`
}

type DelegatedAuditLogEntry struct {
	AuditLogID  string  `json:"auditLogId"`
	CreatedAt   string  `json:"createdAt"`
	ConfirmedAt *string `json:"confirmedAt"`

	Actor  DelegatedAuditActor  `json:"actor"`
	Target DelegatedAuditTarget `json:"target"`

	Action      string `json:"action"`
	ActionLabel string `json:"actionLabel"`
	RiskLevel   string `json:"riskLevel"`
	Capability  string `json:"capability"`

	ResourceType     string `json:"resourceType"`
	ResourceID       string `json:"resourceId"`
	ResourceName     string `json:"resourceName"`
	ResourceImageKey string `json:"resourceImageKey"`

	OperationReason string  `json:"operationReason"`
	CaseReference   *string `json:"caseReference"`

	Result  string `json:"result"`
	BizCode int32  `json:"bizCode"`

	BizCodeLabel string `json:"bizCodeLabel"`

	ResourceVersionBefore string                  `json:"resourceVersionBefore"`
	ResourceVersionAfter  string                  `json:"resourceVersionAfter"`
	ChangedFields         []DelegatedChangedField `json:"changedFields"`

	CorrelationID  string `json:"correlationId"`
	RequestID      string `json:"requestId"`
	IdempotencyKey string `json:"idempotencyKey"`
	Origin         string `json:"origin"`

	UserAgent string `json:"userAgent"`

	NotifiedAt *string `json:"notifiedAt"`
}

type DelegatedSessionSummary struct {
	Session     DelegationSessionData `json:"session"`
	SessionID   string                `json:"sessionId"`
	DisplayCode string                `json:"displayCode"`
	Target      DelegatedAuditTarget  `json:"target"`
	Actor       DelegatedAuditActor   `json:"actor"`
	IssuedAt    string                `json:"issuedAt"`
	EndedAt     *string               `json:"endedAt"`

	DurationSeconds string `json:"durationSeconds"`
	Status          string `json:"status"`

	OperationCount     string `json:"operationCount"`
	RiskOperationCount string `json:"riskOperationCount"`

	PendingAuditCount string `json:"pendingAuditCount"`
	NotifiedSeller    bool   `json:"notifiedSeller"`

	FulfillmentActionCount string `json:"fulfillmentActionCount"`
	FinanceActionCount     string `json:"financeActionCount"`

	AuditRetentionDays string `json:"auditRetentionDays"`

	RevokedAt *string `json:"revokedAt"`

	RevokedByAdminID          *string `json:"revokedByAdminId"`
	RevokedByAdminDisplayName *string `json:"revokedByAdminDisplayName"`
	RevokeReason              *string `json:"revokeReason"`
}

type DelegatedOperationSessionRecord struct {
	SessionID   string               `json:"sessionId"`
	DisplayCode string               `json:"displayCode"`
	Target      DelegatedAuditTarget `json:"target"`
	Actor       DelegatedAuditActor  `json:"actor"`
	Reason      DelegationReasonData `json:"reason"`

	CaseReference *string  `json:"caseReference"`
	Capabilities  []string `json:"capabilities"`
	IssuedAt      string   `json:"issuedAt"`
	ExpiresAt     string   `json:"expiresAt"`
	EndedAt       *string  `json:"endedAt"`

	Status                    string  `json:"status"`
	RevokedAt                 *string `json:"revokedAt"`
	RevokedByAdminID          *string `json:"revokedByAdminId"`
	RevokedByAdminDisplayName *string `json:"revokedByAdminDisplayName"`
	RevokeReason              *string `json:"revokeReason"`
}

func (h *Holder) ListDelegatedAuditLogs(c *gin.Context) {
	sessionID := c.Param("session_id")
	if !delegatedVersionRE.MatchString(sessionID) {
		response.BizStatus(c, bizcode.DelegationSessionNotFound, "找不到指定的代行工作階段")
		return
	}
	page, pageSize, ok := delegatedPaging(c)
	if !ok {
		return
	}
	action, ok := auditFilterValue(c, "action", gwcodemeta.IsKnownDelegationAuditAction)
	if !ok {
		return
	}
	resourceType, ok := auditFilterValue(c, "resource_type", func(v string) bool {
		_, known := gwcodemeta.DelegationResourceTypes[v]
		return known
	})
	if !ok {
		return
	}
	result, ok := auditFilterValue(c, "result", func(v string) bool {
		_, known := gwcodemeta.DelegationAuditResults[v]
		return known
	})
	if !ok {
		return
	}
	dateFrom, dateTo, ok := delegatedDateRange(c)
	if !ok {
		return
	}
	if h.Account == nil {
		zap.L().Error("Delegation.dependency.unwired", zap.String("dep", "Account"), zap.String("path", c.FullPath()))
		response.BizStatus(c, bizcode.DelegationInternalContractMismatch, "代行營運服務設定異常，重試無效")
		return
	}

	resp, err := h.Account.ListDelegationAuditLogs(c.Request.Context(), &accountpb.ListAuditLogsRequest{
		SessionId:          sessionID,
		ActionFilter:       action,
		ResourceTypeFilter: resourceType,
		ResultFilter:       result,
		DateFrom:           dateFrom,
		DateTo:             dateTo,
		Page:               strconv.FormatInt(int64(page), 10),
		PageSize:           strconv.FormatInt(int64(pageSize), 10),
	}, h.Delegation.GrpcDeadlineAuditIntentMs)
	if err != nil {
		delegationGrpcFailure(c, "查詢代行稽核紀錄失敗", err)
		return
	}
	if resp.GetCode() != 0 {
		delegationUpstreamDeny(c, resp.GetCode(), resp.GetMessage())
		return
	}

	records := make([]DelegatedAuditLogEntry, 0, len(resp.GetRecords()))
	for _, entry := range resp.GetRecords() {
		records = append(records, delegatedAuditEntryDTO(entry))
	}
	response.Page(c, records, resp.GetTotal(), resp.GetPage(), resp.GetPageSize())
}

func delegatedAuditEntryDTO(e *accountpb.AuditLogEntry) DelegatedAuditLogEntry {
	changed := make([]DelegatedChangedField, 0, len(e.GetChangedFields()))
	for _, cf := range e.GetChangedFields() {
		changed = append(changed, DelegatedChangedField{
			Field:  cf.GetField(),
			Label:  cf.GetLabel(),
			Before: cf.GetBefore(),
			After:  cf.GetAfter(),
		})
	}
	out := DelegatedAuditLogEntry{
		AuditLogID: e.GetAuditLogId(),
		CreatedAt:  e.GetCreatedAt(),
		Actor: DelegatedAuditActor{
			AdminID:     e.GetActor().GetAdminId(),
			DisplayName: e.GetActor().GetDisplayName(),
		},
		Target: DelegatedAuditTarget{
			StoreID:         e.GetTarget().GetStoreId(),
			SellerAccountID: e.GetTarget().GetSellerAccountId(),
			StoreName:       e.GetTarget().GetStoreName(),
		},
		Action:                e.GetAction(),
		ActionLabel:           e.GetActionLabel(),
		RiskLevel:             e.GetRiskLevel(),
		Capability:            e.GetCapability(),
		ResourceType:          e.GetResourceType(),
		ResourceID:            e.GetResourceId(),
		ResourceName:          e.GetResourceName(),
		ResourceImageKey:      e.GetResourceImageKey(),
		OperationReason:       e.GetOperationReason(),
		Result:                e.GetResult(),
		BizCode:               e.GetBizCode(),
		BizCodeLabel:          bizcode.Message(e.GetBizCode()),
		ResourceVersionBefore: e.GetResourceVersionBefore(),
		ResourceVersionAfter:  e.GetResourceVersionAfter(),
		ChangedFields:         changed,
		CorrelationID:         e.GetCorrelationId(),
		RequestID:             e.GetRequestId(),
		IdempotencyKey:        e.GetIdempotencyKey(),
		Origin:                e.GetOrigin(),
		UserAgent:             e.GetUserAgent(),
	}
	if e.ConfirmedAt != nil {
		v := e.GetConfirmedAt()
		out.ConfirmedAt = &v
	}
	if e.CaseReference != nil {
		v := e.GetCaseReference()
		out.CaseReference = &v
	}
	if e.NotifiedAt != nil {
		v := e.GetNotifiedAt()
		out.NotifiedAt = &v
	}
	return out
}

func (h *Holder) GetDelegatedSessionSummary(c *gin.Context) {
	sessionID := c.Param("session_id")
	if !delegatedVersionRE.MatchString(sessionID) {
		response.BizStatus(c, bizcode.DelegationSessionNotFound, "找不到指定的代行工作階段")
		return
	}
	h.respondSessionSummary(c, sessionID)
}

func (h *Holder) GetCurrentDelegatedSessionSummary(c *gin.Context) {
	credential := c.GetHeader(headerDelegationOperationCredential)
	if credential == "" {
		response.BizStatus(c, bizcode.DelegationCredentialInvalid, "代行憑證無效，請重新建立工作階段")
		return
	}
	if h.Account == nil {
		zap.L().Error("Delegation.dependency.unwired", zap.String("dep", "Account"), zap.String("path", c.FullPath()))
		response.BizStatus(c, bizcode.DelegationInternalContractMismatch, "代行營運服務設定異常，重試無效")
		return
	}

	current, err := h.Account.GetCurrentDelegationSession(c.Request.Context(), credential, false, h.Delegation.GrpcDeadlineCurrentMs)
	if err != nil {
		delegationGrpcFailure(c, "查詢當前代行工作階段失敗", err)
		return
	}
	if current.GetCode() != 0 {
		response.BizStatus(c, current.GetCode(), current.GetMessage())
		return
	}
	sessionID := current.GetData().GetSessionId()
	if sessionID == "" {
		response.BizStatus(c, bizcode.DelegationCredentialInvalid, "代行憑證無效，請重新建立工作階段")
		return
	}
	h.respondSessionSummary(c, sessionID)
}

const headerDelegationOperationCredential = "X-HK-Operation-Session"

func (h *Holder) respondSessionSummary(c *gin.Context, sessionID string) {
	if h.Account == nil {
		zap.L().Error("Delegation.dependency.unwired", zap.String("dep", "Account"), zap.String("path", c.FullPath()))
		response.BizStatus(c, bizcode.DelegationInternalContractMismatch, "代行營運服務設定異常，重試無效")
		return
	}
	resp, err := h.Account.GetDelegationSessionSummary(c.Request.Context(), sessionID, h.Delegation.GrpcDeadlineCurrentMs)
	if err != nil {
		delegationGrpcFailure(c, "查詢代行工作階段摘要失敗", err)
		return
	}
	if resp.GetCode() != 0 {
		delegationUpstreamDeny(c, resp.GetCode(), resp.GetMessage())
		return
	}
	d := resp.GetData()
	if d == nil || d.GetSession() == nil {
		delegationUpstreamFailure(c, "查詢代行工作階段摘要回應不完整", nil)
		return
	}
	out := DelegatedSessionSummary{
		Session:     toDelegationSessionData(d.GetSession()),
		SessionID:   d.GetSessionId(),
		DisplayCode: d.GetDisplayCode(),
		Target: DelegatedAuditTarget{
			StoreID:         d.GetTarget().GetStoreId(),
			SellerAccountID: d.GetTarget().GetSellerAccountId(),
			StoreName:       d.GetTarget().GetStoreName(),
		},
		Actor: DelegatedAuditActor{
			AdminID:     d.GetActor().GetAdminId(),
			DisplayName: d.GetActor().GetDisplayName(),
		},
		IssuedAt:               d.GetIssuedAt(),
		DurationSeconds:        d.GetDurationSeconds(),
		Status:                 d.GetStatus(),
		OperationCount:         d.GetOperationCount(),
		RiskOperationCount:     d.GetRiskOperationCount(),
		PendingAuditCount:      d.GetPendingAuditCount(),
		NotifiedSeller:         d.GetNotifiedSeller(),
		FulfillmentActionCount: d.GetFulfillmentActionCount(),
		FinanceActionCount:     d.GetFinanceActionCount(),
		AuditRetentionDays:     d.GetAuditRetentionDays(),
	}
	if d.EndedAt != nil {
		v := d.GetEndedAt()
		out.EndedAt = &v
	}
	if d.RevokedAt != nil {
		v := d.GetRevokedAt()
		out.RevokedAt = &v
	}
	if d.RevokedByAdminId != nil {
		v := d.GetRevokedByAdminId()
		out.RevokedByAdminID = &v
	}
	if d.RevokedByAdminDisplayName != nil {
		v := d.GetRevokedByAdminDisplayName()
		out.RevokedByAdminDisplayName = &v
	}
	if d.RevokeReason != nil {
		v := d.GetRevokeReason()
		out.RevokeReason = &v
	}
	response.OK(c, out)
}

// @Summary      代行工作階段列表
// @Description  治理回看，唯讀。回答「這段期間誰代行了哪些店」，取代原本只能由後端工程師代跑的維運 SQL。刻意**不提供 status 篩選**：DB 只存 active／revoked，expired 是讀取當下依到期與閒置推導的，把那條推導再寫一次進查詢就有了兩份實作而沒有任何東西守得住；要看已到期的列請讀回應的 status。時間區間比對 issuedAt。
// @Tags         代行營運 (Delegated Operations)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        actor_admin_id  query  string  false  "精確比對某一位操作者的 admin id"
// @Param        store_id        query  string  false  "精確比對某一家店的 store_id"
// @Param        display_code    query  string  false  "精確比對工作階段代號，形如 OPS-0000000ABCDEF"
// @Param        date_from       query  string  false  "起始時間，ISO 8601 UTC（比對 issuedAt）"
// @Param        date_to         query  string  false  "結束時間，ISO 8601 UTC（比對 issuedAt）"
// @Param        page            query  string  false  "頁碼，預設 1"
// @Param        page_size       query  string  false  "每頁筆數，1–50，預設 20（越界回 9260，不靜默夾值）"
// @Success      200  {object}  object{code=int,message=string,data=object{records=[]handler.DelegatedOperationSessionRecord,total=string,page=string,pageSize=string}}
// @Failure      400  {object}  object{code=int,message=string,traceId=string}
// @Failure      401  {object}  object{code=int,message=string,traceId=string}
// @Failure      403  {object}  object{code=int,message=string,traceId=string}
// @Failure      424  {object}  object{code=int,message=string,traceId=string}
// @Router       /admin/delegated-operations [get]
func (h *Holder) ListDelegatedOperations(c *gin.Context) {
	page, pageSize, ok := delegatedPaging(c)
	if !ok {
		return
	}
	actorAdminID, ok := delegationIDFilter(c, "actor_admin_id")
	if !ok {
		return
	}
	storeID, ok := delegationIDFilter(c, "store_id")
	if !ok {
		return
	}
	displayCode := c.Query("display_code")
	if displayCode != "" && !delegatedDisplayCodeRE.MatchString(displayCode) {
		delegationDeny(c, bizcode.DelegationInvalidCommand, "display_code 格式不正確")
		return
	}
	dateFrom, dateTo, ok := delegatedDateRange(c)
	if !ok {
		return
	}
	if !delegationAuthorizationUpstream(h, c, "代行工作階段列表：上游不可用") {
		return
	}

	resp, err := h.Account.ListDelegationSessions(c.Request.Context(), &accountpb.ListSessionsRequest{
		ActorAdminId:  actorAdminID,
		TargetStoreId: storeID,
		DisplayCode:   displayCode,
		DateFrom:      dateFrom,
		DateTo:        dateTo,
		Page:          strconv.FormatInt(int64(page), 10),
		PageSize:      strconv.FormatInt(int64(pageSize), 10),
	}, h.Delegation.GrpcDeadlineCurrentMs)
	if err != nil {
		delegationGrpcFailure(c, "查詢代行工作階段列表失敗", err)
		return
	}
	if resp.GetCode() != 0 {
		delegationUpstreamDeny(c, resp.GetCode(), resp.GetMessage())
		return
	}

	records := make([]DelegatedOperationSessionRecord, 0, len(resp.GetRecords()))
	for _, r := range resp.GetRecords() {
		records = append(records, delegatedSessionRecordDTO(r))
	}
	response.Page(c, records, resp.GetTotal(), resp.GetPage(), resp.GetPageSize())
}

// @Summary      跨工作階段代行稽核紀錄
// @Description  治理回看，唯讀。依店家或操作者跨工作階段查稽核列，列的形狀與 `/{sessionId}/audit-logs` 完全相同（同一份 parser）。beforeSnapshot／afterSnapshot 一律不出現在回應，爭議舉證走維運 SQL。時間區間比對 createdAt。
// @Tags         代行營運 (Delegated Operations)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        actor_admin_id  query  string  false  "精確比對某一位操作者的 admin id"
// @Param        store_id        query  string  false  "精確比對某一家店的 store_id"
// @Param        action          query  string  false  "動作篩選，單值；值域為 DelegationAuditAction"
// @Param        resource_type   query  string  false  "資源類型篩選，單值"  Enums(storefront, product, post, order)
// @Param        result          query  string  false  "結果篩選，單值"  Enums(PENDING, SUCCEEDED, FAILED)
// @Param        date_from       query  string  false  "起始時間，ISO 8601 UTC（比對 createdAt）"
// @Param        date_to         query  string  false  "結束時間，ISO 8601 UTC（比對 createdAt）"
// @Param        page            query  string  false  "頁碼，預設 1"
// @Param        page_size       query  string  false  "每頁筆數，1–50，預設 20（越界回 9260，不靜默夾值）"
// @Success      200  {object}  object{code=int,message=string,data=object{records=[]handler.DelegatedAuditLogEntry,total=string,page=string,pageSize=string}}
// @Failure      400  {object}  object{code=int,message=string,traceId=string}
// @Failure      401  {object}  object{code=int,message=string,traceId=string}
// @Failure      403  {object}  object{code=int,message=string,traceId=string}
// @Failure      424  {object}  object{code=int,message=string,traceId=string}
// @Router       /admin/delegated-operations/audit-logs [get]
func (h *Holder) ListAllDelegatedAuditLogs(c *gin.Context) {
	page, pageSize, ok := delegatedPaging(c)
	if !ok {
		return
	}
	actorAdminID, ok := delegationIDFilter(c, "actor_admin_id")
	if !ok {
		return
	}
	storeID, ok := delegationIDFilter(c, "store_id")
	if !ok {
		return
	}
	action, ok := auditFilterValue(c, "action", gwcodemeta.IsKnownDelegationAuditAction)
	if !ok {
		return
	}
	resourceType, ok := auditFilterValue(c, "resource_type", func(v string) bool {
		_, known := gwcodemeta.DelegationResourceTypes[v]
		return known
	})
	if !ok {
		return
	}
	result, ok := auditFilterValue(c, "result", func(v string) bool {
		_, known := gwcodemeta.DelegationAuditResults[v]
		return known
	})
	if !ok {
		return
	}
	dateFrom, dateTo, ok := delegatedDateRange(c)
	if !ok {
		return
	}
	if !delegationAuthorizationUpstream(h, c, "跨工作階段代行稽核紀錄：上游不可用") {
		return
	}

	resp, err := h.Account.ListAllDelegationAuditLogs(c.Request.Context(), &accountpb.ListAllAuditLogsRequest{
		ActorAdminId:       actorAdminID,
		TargetStoreId:      storeID,
		ActionFilter:       action,
		ResourceTypeFilter: resourceType,
		ResultFilter:       result,
		DateFrom:           dateFrom,
		DateTo:             dateTo,
		Page:               strconv.FormatInt(int64(page), 10),
		PageSize:           strconv.FormatInt(int64(pageSize), 10),
	}, h.Delegation.GrpcDeadlineAuditIntentMs)
	if err != nil {
		delegationGrpcFailure(c, "查詢跨工作階段代行稽核紀錄失敗", err)
		return
	}
	if resp.GetCode() != 0 {
		delegationUpstreamDeny(c, resp.GetCode(), resp.GetMessage())
		return
	}

	records := make([]DelegatedAuditLogEntry, 0, len(resp.GetRecords()))
	for _, entry := range resp.GetRecords() {
		records = append(records, delegatedAuditEntryDTO(entry))
	}
	response.Page(c, records, resp.GetTotal(), resp.GetPage(), resp.GetPageSize())
}

var delegatedDisplayCodeRE = regexp.MustCompile(`^OPS-[0-9A-Z]{13}$`)

func delegationIDFilter(c *gin.Context, name string) (string, bool) {
	raw := c.Query(name)
	if raw == "" {
		return "", true
	}
	if !delegatedVersionRE.MatchString(raw) {
		delegationDeny(c, bizcode.DelegationInvalidCommand, name+" 格式不正確")
		return "", false
	}
	return raw, true
}

func delegatedSessionRecordDTO(r *accountpb.DelegatedOperationSessionRecord) DelegatedOperationSessionRecord {
	out := DelegatedOperationSessionRecord{
		SessionID:   r.GetSessionId(),
		DisplayCode: r.GetDisplayCode(),
		Target: DelegatedAuditTarget{
			StoreID:         r.GetTarget().GetStoreId(),
			SellerAccountID: r.GetTarget().GetSellerAccountId(),
			StoreName:       r.GetTarget().GetStoreName(),
		},
		Actor: DelegatedAuditActor{
			AdminID:     r.GetActor().GetAdminId(),
			DisplayName: r.GetActor().GetDisplayName(),
		},
		Reason: DelegationReasonData{
			Code:                  r.GetReason().GetCode(),
			Label:                 r.GetReason().GetLabel(),
			CaseReferenceRequired: r.GetReason().GetCaseReferenceRequired(),
		},
		Capabilities: append([]string{}, r.GetCapabilities()...),
		IssuedAt:     r.GetIssuedAt(),
		ExpiresAt:    r.GetExpiresAt(),
		Status:       r.GetStatus(),
	}
	if r.CaseReference != nil {
		v := r.GetCaseReference()
		out.CaseReference = &v
	}
	if r.EndedAt != nil {
		v := r.GetEndedAt()
		out.EndedAt = &v
	}
	if r.RevokedAt != nil {
		v := r.GetRevokedAt()
		out.RevokedAt = &v
	}
	if r.RevokedByAdminId != nil {
		v := r.GetRevokedByAdminId()
		out.RevokedByAdminID = &v
	}
	if r.RevokedByAdminDisplayName != nil {
		v := r.GetRevokedByAdminDisplayName()
		out.RevokedByAdminDisplayName = &v
	}
	if r.RevokeReason != nil {
		v := r.GetRevokeReason()
		out.RevokeReason = &v
	}
	return out
}

func auditFilterValue(c *gin.Context, name string, valid func(string) bool) (string, bool) {
	raw := c.Query(name)
	if raw == "" {
		return "", true
	}
	if strings.Contains(raw, ",") {
		response.BizStatus(c, bizcode.DelegationInvalidCommand, name+" 不支援多值")
		return "", false
	}
	if !valid(raw) {
		response.BizStatus(c, bizcode.DelegationInvalidCommand, name+" 不在合法值域內")
		return "", false
	}
	return raw, true
}
