package model

import (
	"errors"
	"slices"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type AuditAction string

const (
	AuditStorefrontUpdate      AuditAction = "STOREFRONT_UPDATE"
	AuditProductCreate         AuditAction = "PRODUCT_CREATE"
	AuditProductUpdate         AuditAction = "PRODUCT_UPDATE"
	AuditProductPublish        AuditAction = "PRODUCT_PUBLISH"
	AuditProductUnpublish      AuditAction = "PRODUCT_UNPUBLISH"
	AuditProductBatchUnpublish AuditAction = "PRODUCT_BATCH_UNPUBLISH"
	AuditProductDelete         AuditAction = "PRODUCT_DELETE"
	AuditProductStockAdjust    AuditAction = "PRODUCT_STOCK_ADJUST"
	AuditProductStockSet       AuditAction = "PRODUCT_STOCK_SET"
	AuditProductDraft          AuditAction = "PRODUCT_DRAFT"
	AuditPostCreate            AuditAction = "POST_CREATE"
	AuditPostUpdate            AuditAction = "POST_UPDATE"
	AuditPostPublish           AuditAction = "POST_PUBLISH"
	AuditPostUnpublish         AuditAction = "POST_UNPUBLISH"
	AuditPostSchedule          AuditAction = "POST_SCHEDULE"
	AuditPostScheduleCancel    AuditAction = "POST_SCHEDULE_CANCEL"
	AuditPostDelete            AuditAction = "POST_DELETE"
	AuditOrderPIIReveal        AuditAction = "ORDER_PII_REVEAL"
	AuditOrderShip             AuditAction = "ORDER_SHIP"
	AuditOrderCancel           AuditAction = "ORDER_CANCEL"
	AuditOrderRefund           AuditAction = "ORDER_REFUND"
	AuditStorefrontRead        AuditAction = "STOREFRONT_READ"
	AuditProductRead           AuditAction = "PRODUCT_READ"
	AuditPostRead              AuditAction = "POST_READ"
	AuditOrderRead             AuditAction = "ORDER_READ"
	AuditMediaUpload           AuditAction = "MEDIA_UPLOAD"
)

type RiskLevel string

const (
	RiskLow    RiskLevel = "LOW"
	RiskMedium RiskLevel = "MEDIUM"
	RiskHigh   RiskLevel = "HIGH"
)

type auditActionRule struct {
	label string
	risk  RiskLevel
}

var auditActions = map[AuditAction]auditActionRule{
	AuditStorefrontUpdate:      {"更新店面資料", RiskMedium},
	AuditProductCreate:         {"建立商品", RiskMedium},
	AuditProductUpdate:         {"編輯商品", RiskMedium},
	AuditProductPublish:        {"上架商品", RiskMedium},
	AuditProductUnpublish:      {"下架商品", RiskMedium},
	AuditProductBatchUnpublish: {"批次下架商品", RiskMedium},
	AuditProductDelete:         {"刪除商品", RiskHigh},
	AuditProductStockAdjust:    {"調整庫存", RiskMedium},
	AuditProductStockSet:       {"設定庫存", RiskMedium},
	AuditProductDraft:          {"商品轉為草稿", RiskMedium},
	AuditPostCreate:            {"建立貼文", RiskMedium},
	AuditPostUpdate:            {"編輯貼文", RiskMedium},
	AuditPostPublish:           {"發布貼文", RiskMedium},
	AuditPostUnpublish:         {"下架貼文", RiskMedium},
	AuditPostSchedule:          {"排程發布貼文", RiskMedium},
	AuditPostScheduleCancel:    {"取消貼文排程", RiskMedium},
	AuditPostDelete:            {"刪除貼文", RiskHigh},
	AuditOrderPIIReveal:        {"查看訂單完整收件資訊", RiskHigh},
	AuditOrderShip:             {"出貨訂單", RiskHigh},
	AuditOrderCancel:           {"取消訂單", RiskHigh},
	AuditOrderRefund:           {"訂單退款", RiskHigh},
	AuditStorefrontRead:        {"查看店面內容", RiskLow},
	AuditProductRead:           {"查看商品", RiskLow},
	AuditPostRead:              {"查看貼文", RiskLow},
	AuditOrderRead:             {"查看訂單", RiskLow},
	AuditMediaUpload:           {"上傳檔案（被拒絕）", RiskLow},
}

func AuditActions() []AuditAction {
	out := make([]AuditAction, 0, len(auditActions))
	for a := range auditActions {
		out = append(out, a)
	}
	slices.Sort(out)
	return out
}

func (a AuditAction) Known() bool {
	_, ok := auditActions[a]
	return ok
}

func (a AuditAction) Label() string {
	if r, ok := auditActions[a]; ok {
		return r.label
	}
	return string(a)
}

func (a AuditAction) RiskLevel() RiskLevel {
	if r, ok := auditActions[a]; ok {
		return r.risk
	}
	return RiskHigh
}

func (a AuditAction) IsRead() bool {
	return a == AuditStorefrontRead || a == AuditProductRead || a == AuditPostRead || a == AuditOrderRead
}

func ReadAuditActions() []string {
	out := []string{}
	for _, a := range AuditActions() {
		if a.IsRead() {
			out = append(out, string(a))
		}
	}
	return out
}

func (a AuditAction) DenialOnly() bool {
	return a == AuditMediaUpload
}

type AuditResult string

const (
	AuditSucceeded AuditResult = "SUCCEEDED"
	AuditFailed    AuditResult = "FAILED"
	AuditReplayed  AuditResult = "REPLAYED"
)

type AuditOrigin string

const (
	AuditInteractive AuditOrigin = "INTERACTIVE"
	AuditScheduled   AuditOrigin = "SCHEDULED"
)

type AuditResourceType string

const (
	ResourceStorefront AuditResourceType = "STOREFRONT"
	ResourceProduct    AuditResourceType = "PRODUCT"
	ResourcePost       AuditResourceType = "POST"
	ResourceOrder      AuditResourceType = "ORDER"
	ResourceMedia      AuditResourceType = "MEDIA"
)

func (t AuditResourceType) Valid() bool {
	return t == ResourceStorefront || t == ResourceProduct || t == ResourcePost || t == ResourceOrder || t == ResourceMedia
}

type ChangedField struct {
	Field  string
	Label  string
	Before string
	After  string
}

type AuditLog struct {
	Items        []AuditItem
	ID           ids.AdminAuditLogID
	SessionID    ids.DelegationSessionID
	Actor        DelegationActor
	Target       DelegationTarget
	Origin       AuditOrigin
	Capability   Capability
	Action       AuditAction
	ResourceType AuditResourceType
	ResourceID   *string
	ResourceName *string
	Result       AuditResult
	ReasonCode   string

	FailureReason *string
	CaseReference string
	RequestID     string
	CorrelationID string

	ResourceVersionBefore *int64
	ResourceVersionAfter  *int64
	ChangedFields         []ChangedField
	UserAgent             *string
	RiskLevel             RiskLevel

	CreatedAt time.Time
}

const ResourceNameMaxRunes = 160

type ScheduledPublishAuditInput struct {
	SessionID  ids.DelegationSessionID
	ScheduleID uuid.UUID
	PostID     uuid.UUID

	Preview string
}

func ScheduledPublishRequestID(scheduleID uuid.UUID) string {
	return "schedule:" + scheduleID.String()
}

type OperationAuditInput struct {
	SessionID    ids.DelegationSessionID
	Capability   Capability
	Action       AuditAction
	ResourceType AuditResourceType

	ResourceID            string
	ResourceName          string
	ResourceVersionBefore *int64

	RequestID     string
	CorrelationID string
	UserAgent     string

	AuditID ids.AdminAuditLogID
}

type OperationOutcome struct {
	ResourceID   string
	ResourceName string

	VersionAfter  int64
	Items         []AuditItem
	ChangedFields []ChangedField
}

type AuditItem struct {
	ResourceID    string
	ResourceName  string
	VersionBefore int64
	VersionAfter  int64
}

type FailureAuditInput struct {
	Session      DelegationSession
	Capability   Capability
	Action       AuditAction
	ResourceType AuditResourceType

	ResourceID string

	ResourceName          string
	ResourceVersionBefore *int64

	RequestID     string
	CorrelationID string
	UserAgent     string

	Cause error
}

var ErrOperationKeyTaken = errors.New("delegation：request_id 已有稽核列")
