package model

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"uuid"
)

const DelegationMaxBatch = delegationMaxBatch

type AuditAction string

const (
	AuditStorefrontUpdate      AuditAction = "STOREFRONT_UPDATE"
	AuditStorefrontLogoUpdate  AuditAction = "STOREFRONT_LOGO_UPDATE"
	AuditStorefrontCoverUpdate AuditAction = "STOREFRONT_COVER_UPDATE"
	AuditProductCreate         AuditAction = "PRODUCT_CREATE"
	AuditProductUpdate         AuditAction = "PRODUCT_UPDATE"
	AuditProductPublish        AuditAction = "PRODUCT_PUBLISH"
	AuditProductUnpublish      AuditAction = "PRODUCT_UNPUBLISH"
	AuditProductBatchUnpublish AuditAction = "PRODUCT_BATCH_UNPUBLISH"
	AuditPostCreate            AuditAction = "POST_CREATE"
	AuditPostUpdate            AuditAction = "POST_UPDATE"
	AuditPostPublish           AuditAction = "POST_PUBLISH"
	AuditPostUnpublish         AuditAction = "POST_UNPUBLISH"
	AuditPostSchedule          AuditAction = "POST_SCHEDULE"
	AuditOrderPIIReveal        AuditAction = "ORDER_PII_REVEAL"
	AuditStorefrontRead        AuditAction = "STOREFRONT_READ"
	AuditProductRead           AuditAction = "PRODUCT_READ"
	AuditPostRead              AuditAction = "POST_READ"
	AuditOrderRead             AuditAction = "ORDER_READ"
	AuditCorrection            AuditAction = "AUDIT_CORRECTION"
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
	AuditStorefrontLogoUpdate:  {"更新商店 Logo", RiskMedium},
	AuditStorefrontCoverUpdate: {"更新商店封面", RiskMedium},
	AuditProductCreate:         {"建立商品", RiskMedium},
	AuditProductUpdate:         {"編輯商品", RiskMedium},
	AuditProductPublish:        {"上架商品", RiskHigh},
	AuditProductUnpublish:      {"下架商品", RiskHigh},
	AuditProductBatchUnpublish: {"批次下架商品", RiskHigh},
	AuditPostCreate:            {"建立貼文", RiskMedium},
	AuditPostUpdate:            {"編輯貼文", RiskMedium},
	AuditPostPublish:           {"發布貼文", RiskHigh},
	AuditPostUnpublish:         {"下架貼文", RiskHigh},
	AuditPostSchedule:          {"排程發布貼文", RiskHigh},
	AuditOrderPIIReveal:        {"查看訂單完整收件資訊", RiskHigh},
	AuditStorefrontRead:        {"查看店面內容（被拒絕）", RiskLow},
	AuditProductRead:           {"查看商品（被拒絕）", RiskLow},
	AuditPostRead:              {"查看貼文（被拒絕）", RiskLow},
	AuditOrderRead:             {"查看訂單（被拒絕）", RiskLow},
	AuditCorrection:            {"稽核補正（維運）", RiskLow},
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

func (a AuditAction) ReadDenial() bool {
	return a == AuditStorefrontRead || a == AuditProductRead || a == AuditPostRead || a == AuditOrderRead
}

func (a AuditAction) DenialOnly() bool {
	return a.ReadDenial() || a == AuditMediaUpload
}

func (a AuditAction) MayNotifySeller() bool {
	return !a.DenialOnly() && a != AuditOrderPIIReveal && a != AuditCorrection
}

type AuditResult string

const (
	AuditPending   AuditResult = "PENDING"
	AuditSucceeded AuditResult = "SUCCEEDED"
	AuditFailed    AuditResult = "FAILED"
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
	Replay       json.RawMessage
	ID           uuid.UUID
	SessionID    int64
	Actor        DelegationActor
	Target       DelegationTarget
	Origin       AuditOrigin
	Capability   Capability
	Action       AuditAction
	ResourceType AuditResourceType
	ResourceID   *string
	ResourceName *string
	Result       AuditResult

	BizCode         *int32
	FailureReason   *string
	OperationReason *string
	CaseReference   *string
	RequestID       string
	CorrelationID   string
	IdempotencyKey  *string

	ResourceVersionBefore *int64
	ResourceVersionAfter  *int64
	ChangedFields         []ChangedField
	UserAgent             *string
	RiskLevel             RiskLevel
	NotifySeller          bool

	NotifiedAt  *time.Time
	CreatedAt   time.Time
	ConfirmedAt *time.Time
}

type AuditIntentInput struct {
	SessionID    int64
	Capability   Capability
	Action       AuditAction
	ResourceType AuditResourceType

	ResourceID   string
	ResourceName string

	OperationReason       string
	ResourceVersionBefore *int64

	BeforeSnapshot json.RawMessage

	IdempotencyKey string
	RequestID      string
	CorrelationID  string
	UserAgent      string
	PayloadHash    string
	NotifySeller   bool
	Origin         AuditOrigin
}

type AuditIntent struct {
	AuditLogID uuid.UUID
	Replayed   bool
	Result     AuditResult
}

const ResourceNameMaxRunes = 160

type AuditIntentOutcome struct {
	Intent AuditIntent
	Err    error
}

type AuditConfirmInput struct {
	AuditLogID uuid.UUID

	Result AuditResult

	BizCode int32

	FailureReason string

	ResourceID           *string
	ResourceVersionAfter *int64
	AfterSnapshot        json.RawMessage
	ChangedFields        []ChangedField
}

type ScheduledPublishAuditInput struct {
	SessionID  int64
	ScheduleID uuid.UUID
	PostID     uuid.UUID

	Preview string
}

func ScheduledPublishIdempotencyKey(scheduleID uuid.UUID) string {
	return "schedule:" + scheduleID.String()
}

type OperationAuditInput struct {
	SessionID    int64
	Capability   Capability
	Action       AuditAction
	ResourceType AuditResourceType

	ResourceID            string
	ResourceName          string
	ResourceVersionBefore *int64

	OperationReason string
	NotifySeller    bool

	RequestID     string
	CorrelationID string
	UserAgent     string

	PayloadHash string
}

type OperationOutcome struct {
	ResourceID   string
	ResourceName string

	VersionAfter int64
	Items        []AuditItem
	Snapshot     json.RawMessage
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

	OperationReason string

	RequestID     string
	CorrelationID string
	UserAgent     string

	Cause error
}

const OperationReasonMaxRunes = 100

func LegalOperationReason(raw string) (string, bool) {
	reason := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(reason); n == 0 || n > OperationReasonMaxRunes {
		return "", false
	}
	if strings.ContainsFunc(reason, unicode.IsControl) {
		return "", false
	}
	return reason, true
}

var ErrOperationKeyTaken = errors.New("delegation：request_id 已有稽核列")
