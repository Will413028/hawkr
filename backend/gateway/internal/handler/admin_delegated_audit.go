package handler

import (
	"github.com/Will413028/hawkr/gateway/internal/response"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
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

	ReasonCode    string `json:"reasonCode"`
	ReasonLabel   string `json:"reasonLabel"`
	CaseReference string `json:"caseReference"`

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

	CaseReference string   `json:"caseReference"`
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
