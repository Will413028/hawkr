package delegation

import (
	"context"

	"github.com/Will413028/hawkr/gateway/internal/authz"
	"github.com/Will413028/hawkr/gateway/internal/config"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	accountpb "github.com/Will413028/hawkr/go-pkg/proto/account"
	commonpb "github.com/Will413028/hawkr/go-pkg/proto/common"
	"go.uber.org/zap"
)

const auditResultPending = "PENDING"

type AuditClient interface {
	RecordAuditIntent(ctx context.Context, req *accountpb.RecordAuditIntentRequest, deadlineMs int) (*accountpb.RecordAuditIntentResponse, error)
	ConfirmAuditResult(ctx context.Context, req *accountpb.ConfirmAuditResultRequest, deadlineMs int) (*accountpb.ConfirmAuditResultResponse, error)
	RecordAuditIntentBatch(ctx context.Context, req *accountpb.RecordAuditIntentBatchRequest, deadlineMs int) (*accountpb.RecordAuditIntentBatchResponse, error)
	ConfirmAuditResultBatch(ctx context.Context, req *accountpb.ConfirmAuditResultBatchRequest, deadlineMs int) (*accountpb.ConfirmAuditResultBatchResponse, error)
}

type Orchestrator struct {
	Audit AuditClient
	Cfg   config.DelegationConfig
}

type Denial struct {
	Code    int32
	Message string
}

func Deny(code int32, message string) *Denial { return &Denial{Code: code, Message: message} }

type Resource struct {
	ID       string
	Name     string
	ImageKey string
	Version  string

	Fields map[string]any

	Payload any
}

type Spec struct {
	Session      *accountpb.OperationSessionSummary
	Action       string
	ResourceType string
	ReadCap      authz.AdminCapability
	WriteCap     authz.AdminCapability

	IdempotencyKey string
	PayloadHash    string
	Origin         string

	RequestID     string
	CorrelationID string
	UserAgent     string

	ResourceID string

	ResourceName string

	SnapshotFields []string

	SnapshotOverride map[string]any

	ReadBefore func(ctx context.Context, dctx *commonpb.DelegationContext) (*Resource, *Denial)

	Write func(ctx context.Context, dctx *commonpb.DelegationContext) (*Resource, *Denial)
}

type Result struct {
	AuditLogID string
	Version    string
	Resource   any
}

func (o *Orchestrator) Orchestrate(ctx context.Context, spec Spec) (*Result, *Denial) {
	if o == nil || o.Audit == nil {
		zap.L().Error("Delegation.dependency.unwired", zap.String("dep", "Audit"), zap.String("op", "Orchestrate"))
		return nil, Deny(bizcode.DelegationInternalContractMismatch, "代行營運服務設定異常，重試無效")
	}

	var before *Resource
	if spec.ReadBefore != nil {
		res, denial := spec.ReadBefore(ctx, o.Context(spec, spec.ReadCap, ""))
		if denial != nil {
			if denial.Code == bizcode.DelegationResourceNotOwned {
				o.RecordReadDenial(ctx, ReadDenial{
					Session:       spec.Session,
					ResourceType:  spec.ResourceType,
					ResourceID:    spec.ResourceID,
					BizCode:       denial.Code,
					RequestID:     spec.RequestID,
					CorrelationID: spec.CorrelationID,
					UserAgent:     spec.UserAgent,
				})
			}
			return nil, denial
		}
		before = res
	}
	if before == nil {
		before = &Resource{}
	}

	resourceID := spec.ResourceID
	if resourceID == "" {
		resourceID = before.ID
	}
	resourceName := before.Name
	if resourceName == "" {
		resourceName = spec.ResourceName
	}
	beforeProjection := Project(spec.ResourceType, before.Fields)
	if spec.SnapshotOverride != nil {
		beforeProjection = spec.SnapshotOverride
	}
	beforeSnapshot, oversize := MarshalSnapshot(beforeProjection)
	if oversize {
		zap.L().Warn("DelegationDiff.project.truncated",
			zap.String("resourceType", spec.ResourceType), zap.String("phase", "before"))
	}

	intent, err := o.Audit.RecordAuditIntent(ctx, &accountpb.RecordAuditIntentRequest{
		SessionId:             spec.Session.GetSessionId(),
		Capability:            string(spec.WriteCap),
		Action:                spec.Action,
		ResourceType:          spec.ResourceType,
		ResourceId:            resourceID,
		ResourceName:          resourceName,
		ResourceVersionBefore: before.Version,
		BeforeSnapshotJson:    beforeSnapshot,
		IdempotencyKey:        spec.IdempotencyKey,
		RequestId:             spec.RequestID,
		CorrelationId:         spec.CorrelationID,
		UserAgent:             spec.UserAgent,
		PayloadHash:           spec.PayloadHash,
		Origin:                spec.origin(),
	}, o.Cfg.GrpcDeadlineAuditIntentMs)
	if err != nil {
		return nil, Deny(bizcode.DelegationAuditIntentFailed, "稽核紀錄寫入失敗，操作未執行")
	}
	if intent.GetCode() != 0 {
		return nil, Deny(intent.GetCode(), intent.GetMessage())
	}
	auditLogID := intent.GetData().GetAuditLogId()
	if intent.GetData().GetReplayed() {
		if intent.GetData().GetResult() == auditResultPending {
			o.confirm(ctx, &accountpb.ConfirmAuditResultRequest{
				AuditLogId:           auditLogID,
				Result:               "SUCCEEDED",
				BizCode:              0,
				ResourceId:           resourceID,
				ResourceVersionAfter: before.Version,
				AfterSnapshotJson:    beforeSnapshot,
			})
		}
		return &Result{AuditLogID: auditLogID, Version: before.Version, Resource: before.Payload}, nil
	}

	after, denial := spec.Write(ctx, o.Context(spec, spec.WriteCap, auditLogID))
	if denial != nil {
		o.confirm(ctx, &accountpb.ConfirmAuditResultRequest{
			AuditLogId: auditLogID,
			Result:     "FAILED",
			BizCode:    denial.Code,
			ResourceId: resourceID,
		})
		return nil, denial
	}
	if after == nil {
		after = &Resource{}
	}

	afterProjection := Project(spec.ResourceType, after.Fields)
	if spec.SnapshotOverride != nil {
		afterProjection = spec.SnapshotOverride
	}
	afterSnapshot, oversizeAfter := MarshalSnapshot(afterProjection)
	if oversizeAfter {
		zap.L().Warn("DelegationDiff.project.truncated",
			zap.String("resourceType", spec.ResourceType), zap.String("phase", "after"))
	}
	confirmedResourceID := after.ID
	if confirmedResourceID == "" {
		confirmedResourceID = resourceID
	}

	o.confirm(ctx, &accountpb.ConfirmAuditResultRequest{
		AuditLogId:           auditLogID,
		Result:               "SUCCEEDED",
		BizCode:              0,
		ResourceId:           confirmedResourceID,
		ResourceVersionAfter: after.Version,
		AfterSnapshotJson:    afterSnapshot,
		ChangedFields:        Diff(spec.ResourceType, beforeProjection, afterProjection, spec.SnapshotFields),
	})

	return &Result{AuditLogID: auditLogID, Version: after.Version, Resource: after.Payload}, nil
}

func (o *Orchestrator) confirm(ctx context.Context, req *accountpb.ConfirmAuditResultRequest) {
	ctx = context.WithoutCancel(ctx)
	resp, err := o.Audit.ConfirmAuditResult(ctx, req, o.Cfg.GrpcDeadlineAuditConfirmMs)
	if err != nil {
		zap.L().Warn("DelegationAudit.confirm.failed",
			zap.String("auditLogId", req.GetAuditLogId()), zap.Error(err))
		return
	}
	if resp.GetCode() != 0 {
		zap.L().Warn("DelegationAudit.confirm.rejected",
			zap.String("auditLogId", req.GetAuditLogId()), zap.Int32("code", resp.GetCode()))
	}
}

func (o *Orchestrator) Context(spec Spec, cap authz.AdminCapability, auditLogID string) *commonpb.DelegationContext {
	return &commonpb.DelegationContext{
		SessionId:       spec.Session.GetSessionId(),
		OperatorAdminId: spec.Session.GetActor().GetAdminId(),
		Capability:      string(cap),
		AuditLogId:      auditLogID,
		IdempotencyKey:  spec.IdempotencyKey,
	}
}

func (s Spec) origin() string {
	if s.Origin == "" {
		return "interactive"
	}
	return s.Origin
}

func readDenialAction(resourceType string) string {
	switch resourceType {
	case "storefront":
		return "STOREFRONT_READ"
	case "product":
		return "PRODUCT_READ"
	case "order":
		return "ORDER_READ"
	default:
		return ""
	}
}

func ReadDenialCapability(resourceType string) authz.AdminCapability {
	switch resourceType {
	case "storefront":
		return authz.AdminCapStorefrontRead
	case "product":
		return authz.AdminCapProductsRead
	case "order":
		return authz.AdminCapOrdersRead
	default:
		return ""
	}
}

type ReadDenial struct {
	Session      *accountpb.OperationSessionSummary
	ResourceType string
	ResourceID   string

	Capability authz.AdminCapability
	BizCode    int32

	RequestID     string
	CorrelationID string
	UserAgent     string
}

func (o *Orchestrator) RecordReadDenial(ctx context.Context, d ReadDenial) {
	if o == nil || o.Audit == nil || d.Session == nil {
		if o == nil || o.Audit == nil {
			zap.L().Error("Delegation.dependency.unwired", zap.String("dep", "Audit"), zap.String("op", "RecordReadDenial"))
		}
		return
	}
	action := readDenialAction(d.ResourceType)
	if action == "" {
		return
	}
	capability := d.Capability
	if capability == "" {
		capability = ReadDenialCapability(d.ResourceType)
	}
	intent, err := o.Audit.RecordAuditIntent(ctx, &accountpb.RecordAuditIntentRequest{
		SessionId:     d.Session.GetSessionId(),
		Capability:    string(capability),
		Action:        action,
		ResourceType:  d.ResourceType,
		ResourceId:    d.ResourceID,
		Origin:        "interactive",
		RequestId:     d.RequestID,
		CorrelationId: d.CorrelationID,
		UserAgent:     d.UserAgent,
	}, o.Cfg.GrpcDeadlineAuditIntentMs)
	if err != nil || intent.GetCode() != 0 {
		zap.L().Warn("DelegationAudit.readDenial.intentFailed",
			zap.String("resourceType", d.ResourceType), zap.Int32("bizCode", d.BizCode))
		return
	}
	o.confirm(ctx, &accountpb.ConfirmAuditResultRequest{
		AuditLogId: intent.GetData().GetAuditLogId(),
		Result:     "FAILED",
		BizCode:    d.BizCode,
		ResourceId: d.ResourceID,
	})
}

type ReadSuccess struct {
	Session      *accountpb.OperationSessionSummary
	ResourceType string
	ResourceID   string

	RequestID     string
	CorrelationID string
	UserAgent     string
}

func (o *Orchestrator) RecordReadSuccess(ctx context.Context, d ReadSuccess) *Denial {
	if o == nil || o.Audit == nil || d.Session == nil {
		zap.L().Error("Delegation.dependency.unwired", zap.String("dep", "Audit"), zap.String("op", "RecordReadSuccess"))
		return Deny(bizcode.DelegationInternalContractMismatch, "代行營運服務設定異常，重試無效")
	}
	action := readDenialAction(d.ResourceType)
	if action == "" {
		zap.L().Error("DelegationAudit.readSuccess.unknownResource", zap.String("resourceType", d.ResourceType))
		return Deny(bizcode.DelegationInternalContractMismatch, "代行營運服務設定異常，重試無效")
	}
	intent, err := o.Audit.RecordAuditIntent(ctx, &accountpb.RecordAuditIntentRequest{
		SessionId:     d.Session.GetSessionId(),
		Capability:    string(ReadDenialCapability(d.ResourceType)),
		Action:        action,
		ResourceType:  d.ResourceType,
		ResourceId:    d.ResourceID,
		Origin:        "interactive",
		RequestId:     d.RequestID,
		CorrelationId: d.CorrelationID,
		UserAgent:     d.UserAgent,
	}, o.Cfg.GrpcDeadlineAuditIntentMs)
	if err != nil {
		return Deny(bizcode.DelegationAuditIntentFailed, "稽核紀錄寫入失敗，操作未執行")
	}
	if intent.GetCode() != 0 {
		return Deny(intent.GetCode(), intent.GetMessage())
	}
	confirmed, err := o.Audit.ConfirmAuditResult(context.WithoutCancel(ctx), &accountpb.ConfirmAuditResultRequest{
		AuditLogId: intent.GetData().GetAuditLogId(),
		Result:     "SUCCEEDED",
		ResourceId: d.ResourceID,
	}, o.Cfg.GrpcDeadlineAuditConfirmMs)
	if err != nil {
		return Deny(bizcode.DelegationAuditIntentFailed, "稽核紀錄寫入失敗，操作未執行")
	}
	if confirmed.GetCode() != 0 {
		return Deny(confirmed.GetCode(), confirmed.GetMessage())
	}
	return nil
}
