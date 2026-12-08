package delegation

import (
	"context"

	"github.com/Will413028/hawkr/gateway/internal/authz"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	accountpb "github.com/Will413028/hawkr/go-pkg/proto/account"
	commonpb "github.com/Will413028/hawkr/go-pkg/proto/common"
	"go.uber.org/zap"
)

type BatchItem struct {
	ResourceID      string
	ExpectedVersion string
}

type BatchWriteItem struct {
	ResourceID      string
	ExpectedVersion string
	AuditLogID      string
}

type BatchWriteResult struct {
	ResourceID string
	OK         bool
	Code       int32
	Version    string

	Fields map[string]any
}

type BatchResultItem struct {
	ResourceID string
	OK         bool
	Code       int32
	Version    string
	AuditLogID string
}

type BatchSpec struct {
	Session      *accountpb.OperationSessionSummary
	Action       string
	ResourceType string
	ReadCap      authz.AdminCapability
	WriteCap     authz.AdminCapability

	OperationReason string

	NotifySeller   bool
	IdempotencyKey string
	PayloadHash    string

	SnapshotFields []string

	RequestID     string
	CorrelationID string
	UserAgent     string

	Items []BatchItem

	ReadBatch func(ctx context.Context, dctx *commonpb.DelegationContext) (map[string]*Resource, *Denial)

	WriteBatch func(ctx context.Context, dctx *commonpb.DelegationContext, items []BatchWriteItem) ([]BatchWriteResult, *Denial)

	AfterFields func(before map[string]any) map[string]any
}

func (o *Orchestrator) OrchestrateBatch(ctx context.Context, spec BatchSpec) ([]BatchResultItem, *Denial) {
	if o == nil || o.Audit == nil {
		zap.L().Error("Delegation.dependency.unwired", zap.String("dep", "Audit"), zap.String("op", "OrchestrateBatch"))
		return nil, Deny(bizcode.DelegationInternalContractMismatch, "代行營運服務設定異常，重試無效")
	}

	befores := map[string]*Resource{}
	if spec.ReadBatch != nil {
		res, denial := spec.ReadBatch(ctx, o.batchContext(spec, spec.ReadCap, ""))
		if denial != nil {
			return nil, denial
		}
		befores = res
	}

	intentReq := &accountpb.RecordAuditIntentBatchRequest{
		Items: make([]*accountpb.RecordAuditIntentRequest, 0, len(spec.Items)),
	}
	beforeProjections := make([]map[string]any, len(spec.Items))
	for i, item := range spec.Items {
		before := befores[item.ResourceID]
		if before == nil {
			before = &Resource{}
		}
		beforeProjections[i] = Project(spec.ResourceType, before.Fields)
		snapshot, oversize := MarshalSnapshot(beforeProjections[i])
		if oversize {
			zap.L().Warn("DelegationDiff.project.truncated",
				zap.String("resourceType", spec.ResourceType), zap.String("phase", "before"))
		}
		intentReq.Items = append(intentReq.Items, &accountpb.RecordAuditIntentRequest{
			SessionId:             spec.Session.GetSessionId(),
			Capability:            string(spec.WriteCap),
			Action:                spec.Action,
			ResourceType:          spec.ResourceType,
			ResourceId:            item.ResourceID,
			ResourceName:          before.Name,
			OperationReason:       spec.OperationReason,
			ResourceVersionBefore: before.Version,
			BeforeSnapshotJson:    snapshot,
			IdempotencyKey:        spec.IdempotencyKey + ":" + item.ResourceID,
			RequestId:             spec.RequestID,
			CorrelationId:         spec.CorrelationID,
			UserAgent:             spec.UserAgent,
			PayloadHash:           spec.PayloadHash,
			NotifySeller:          spec.NotifySeller,
			Origin:                "interactive",
		})
	}

	intentResp, err := o.Audit.RecordAuditIntentBatch(ctx, intentReq, o.Cfg.GrpcDeadlineBatchAuditIntentMs)
	if err != nil {
		return nil, Deny(bizcode.DelegationAuditIntentFailed, "稽核紀錄寫入失敗，操作未執行")
	}
	if intentResp.GetCode() != 0 {
		return nil, Deny(intentResp.GetCode(), intentResp.GetMessage())
	}

	results := make([]BatchResultItem, len(spec.Items))
	writeItems := make([]BatchWriteItem, 0, len(spec.Items))
	indexByResource := map[string]int{}
	for i, item := range spec.Items {
		results[i] = BatchResultItem{ResourceID: item.ResourceID}
		indexByResource[item.ResourceID] = i

		var itemResult *accountpb.RecordAuditIntentItemResult
		if i < len(intentResp.GetResults()) {
			itemResult = intentResp.GetResults()[i]
		}
		if itemResult == nil || !itemResult.GetOk() {
			results[i].OK = false
			results[i].Code = bizcode.DelegationAuditIntentFailed
			if before := befores[item.ResourceID]; before != nil {
				results[i].Version = before.Version
			}
			continue
		}
		results[i].AuditLogID = itemResult.GetData().GetAuditLogId()
		writeItems = append(writeItems, BatchWriteItem{
			ResourceID:      item.ResourceID,
			ExpectedVersion: item.ExpectedVersion,
			AuditLogID:      results[i].AuditLogID,
		})
	}

	if len(writeItems) == 0 {
		return results, nil
	}

	writeResults, denial := spec.WriteBatch(ctx, o.batchContext(spec, spec.WriteCap, ""), writeItems)
	if denial != nil {
		confirms := make([]*accountpb.ConfirmAuditResultRequest, 0, len(writeItems))
		for _, wi := range writeItems {
			i := indexByResource[wi.ResourceID]
			results[i].OK = false
			results[i].Code = denial.Code
			confirms = append(confirms, &accountpb.ConfirmAuditResultRequest{
				AuditLogId: wi.AuditLogID,
				Result:     "FAILED",
				BizCode:    denial.Code,
				ResourceId: wi.ResourceID,
			})
		}
		o.confirmBatch(ctx, confirms)
		return results, nil
	}

	confirms := make([]*accountpb.ConfirmAuditResultRequest, 0, len(writeResults))
	confirmed := make(map[string]bool, len(writeResults))
	for _, wr := range writeResults {
		i, ok := indexByResource[wr.ResourceID]
		if !ok {
			continue
		}
		confirmed[wr.ResourceID] = true
		results[i].OK = wr.OK
		results[i].Code = wr.Code
		results[i].Version = wr.Version

		confirm := &accountpb.ConfirmAuditResultRequest{
			AuditLogId: results[i].AuditLogID,
			ResourceId: wr.ResourceID,
			BizCode:    wr.Code,
		}
		if wr.OK {
			afterFields := wr.Fields
			if afterFields == nil && spec.AfterFields != nil {
				afterFields = spec.AfterFields(befores[wr.ResourceID].fields())
			}
			afterProjection := Project(spec.ResourceType, afterFields)
			snapshot, oversize := MarshalSnapshot(afterProjection)
			if oversize {
				zap.L().Warn("DelegationDiff.project.truncated",
					zap.String("resourceType", spec.ResourceType), zap.String("phase", "after"))
			}
			confirm.Result = "SUCCEEDED"
			confirm.BizCode = 0
			confirm.ResourceVersionAfter = wr.Version
			confirm.AfterSnapshotJson = snapshot
			confirm.ChangedFields = Diff(spec.ResourceType, beforeProjections[i], afterProjection, spec.SnapshotFields)
		} else {
			confirm.Result = "FAILED"
		}
		confirms = append(confirms, confirm)
	}

	for _, wi := range writeItems {
		if confirmed[wi.ResourceID] {
			continue
		}
		i, ok := indexByResource[wi.ResourceID]
		if !ok {
			continue
		}
		zap.L().Warn("DelegationAudit.batch.resultMissing",
			zap.String("resourceType", spec.ResourceType), zap.String("resourceId", wi.ResourceID))
		results[i].OK = false
		if results[i].Code == 0 {
			results[i].Code = bizcode.DelegationUpstreamUnavailable
		}
		confirms = append(confirms, &accountpb.ConfirmAuditResultRequest{
			AuditLogId: results[i].AuditLogID,
			ResourceId: wi.ResourceID,
			Result:     "FAILED",
			BizCode:    results[i].Code,
		})
	}

	o.confirmBatch(ctx, confirms)

	return results, nil
}

func (o *Orchestrator) confirmBatch(ctx context.Context, items []*accountpb.ConfirmAuditResultRequest) {
	if len(items) == 0 {
		return
	}
	ctx = context.WithoutCancel(ctx)
	resp, err := o.Audit.ConfirmAuditResultBatch(ctx, &accountpb.ConfirmAuditResultBatchRequest{Items: items},
		o.Cfg.GrpcDeadlineBatchAuditConfirmMs)
	if err != nil {
		zap.L().Warn("DelegationAudit.confirmBatch.failed",
			zap.Int("items", len(items)), zap.Error(err))
		return
	}
	if resp.GetCode() != 0 {
		zap.L().Warn("DelegationAudit.confirmBatch.rejected",
			zap.Int("items", len(items)), zap.Int32("code", resp.GetCode()))
	}
}

func (o *Orchestrator) batchContext(spec BatchSpec, cap authz.AdminCapability, auditLogID string) *commonpb.DelegationContext {
	return &commonpb.DelegationContext{
		SessionId:       spec.Session.GetSessionId(),
		OperatorAdminId: spec.Session.GetActor().GetAdminId(),
		Capability:      string(cap),
		OperationReason: spec.OperationReason,
		AuditLogId:      auditLogID,
		IdempotencyKey:  spec.IdempotencyKey,
	}
}

func (r *Resource) fields() map[string]any {
	if r == nil {
		return nil
	}
	return r.Fields
}
