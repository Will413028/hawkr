package delegation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
)

type DelegatedMethod struct {
	Capability Capability
	Action     AuditAction
	Resource   AuditResourceType
}

type DelegatedCaller struct {
	Session       DelegationSession
	Method        DelegatedMethod
	CorrelationID string
	UserAgent     string
}

type DelegatedWrite struct {
	RequestID uuid.UUID

	ResourceID string

	ResourceName string

	Version *int64

	PayloadHash string
}

type DelegatedWriteResult struct {
	Store      seller.Store
	AuditLogID uuid.UUID
	ResourceID string
	Items      []model.AuditItem
	Snapshot   json.RawMessage
	Replayed   bool
}

func ReplayedSnapshot[T any](res DelegatedWriteResult) (T, error) {
	var out T
	if len(res.Snapshot) == 0 {
		return out, fmt.Errorf("delegation：重送的稽核列 %s 沒有寫入後的快照", res.AuditLogID)
	}
	if err := json.Unmarshal(res.Snapshot, &out); err != nil {
		return out, fmt.Errorf("delegation：重送的稽核列 %s 的快照：%w", res.AuditLogID, err)
	}
	return out, nil
}

func DelegatedPayloadHash(parts ...any) string {
	raw, _ := json.Marshal(parts)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (m *Module) operableStore(ctx context.Context, storeID int64) (seller.Store, error) {
	st, state, err := readStore(ctx, m.seller, storeID)
	switch {
	case err != nil:
		return seller.Store{}, err
	case !state.Found:
		return seller.Store{}, model.Deny(model.DenialStoreNotDelegable, "店家不存在")
	case state.Closed:
		return seller.Store{}, model.Deny(model.DenialStoreClosed, "%s", state.UnavailableText)
	case !state.Operable:
		return seller.Store{}, model.Deny(model.DenialStoreNotOperable, "%s", state.UnavailableText)
	}
	return st, nil
}

func (m *Module) AuthorizeDelegated(ctx context.Context, c DelegatedCaller) error {
	err := model.CheckSession(c.Session, c.Method.Capability)
	if err != nil {
		m.recordFailure(ctx, c, DelegatedWrite{}, err)
	}
	return err
}

func (m *Module) DelegatedRead(ctx context.Context, c DelegatedCaller, read func(ctx context.Context, st seller.Store) error) error {
	err := model.CheckSession(c.Session, c.Method.Capability)
	var st seller.Store
	if err == nil {
		st, err = m.operableStore(ctx, c.Session.Target.StoreID)
	}
	if err != nil {
		m.recordFailure(ctx, c, DelegatedWrite{}, err)
		return err
	}
	return read(ctx, st)
}

func (m *Module) DelegatedWrite(ctx context.Context, c DelegatedCaller, w DelegatedWrite, do func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) error) (DelegatedWriteResult, error) {
	if w.PayloadHash == "" {
		err := model.Deny(model.DenialInvalidCommand, "請求內容雜湊為必填")
		m.recordFailure(ctx, c, w, err)
		return DelegatedWriteResult{}, err
	}
	res, err := m.delegatedWrite(ctx, c, w, do)
	if err != nil {
		var rr replayReadError
		if !errors.As(err, &rr) {
			m.recordFailure(ctx, c, w, err)
		}
		return DelegatedWriteResult{}, err
	}
	return res, nil
}

type replayReadError struct{ error }

func (e replayReadError) Unwrap() error { return e.error }

func auditPayloadHash(w DelegatedWrite) string {
	return w.PayloadHash
}

func auditInput(c DelegatedCaller, w DelegatedWrite) model.OperationAuditInput {
	return model.OperationAuditInput{
		SessionID: c.Session.ID, Capability: c.Method.Capability, Action: c.Method.Action, ResourceType: c.Method.Resource,
		ResourceID: w.ResourceID, ResourceName: w.ResourceName, ResourceVersionBefore: w.Version,
		RequestID: w.RequestID.String(), CorrelationID: c.CorrelationID, UserAgent: c.UserAgent, PayloadHash: auditPayloadHash(w),
	}
}

func (m *Module) delegatedWrite(ctx context.Context, c DelegatedCaller, w DelegatedWrite, do func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) error) (DelegatedWriteResult, error) {
	in := auditInput(c, w)
	log, found, err := m.audit.LookupOperation(ctx, in)
	if err != nil {
		return DelegatedWriteResult{}, err
	}
	if found {
		return m.replayResult(ctx, c, log)
	}
	if err := model.CheckSession(c.Session, c.Method.Capability); err != nil {
		return DelegatedWriteResult{}, err
	}
	st, err := m.operableStore(ctx, c.Session.Target.StoreID)
	if err != nil {
		return DelegatedWriteResult{}, err
	}
	doErr := do(ctx, st, actorOf(in, c))
	if doErr != nil {
		if log, found, lerr := m.audit.LookupOperation(ctx, in); lerr == nil && found {
			return m.replayResult(ctx, c, log)
		}
		if errors.Is(doErr, model.ErrOperationKeyTaken) {
			return DelegatedWriteResult{}, fmt.Errorf("delegation：並行的請求 %s 寫下的稽核列讀不到", in.RequestID)
		}
		return DelegatedWriteResult{}, doErr
	}
	log, found, err = m.audit.LookupOperation(ctx, in)
	if err != nil {
		return DelegatedWriteResult{}, err
	}
	if !found {
		return DelegatedWriteResult{}, fmt.Errorf("delegation：代行寫入 %s 成功，卻沒有稽核列（不變式被破壞：資源模組沒發事件？）", in.RequestID)
	}
	out := DelegatedWriteResult{Store: st, AuditLogID: log.ID}
	if log.ResourceID != nil {
		out.ResourceID = *log.ResourceID
	}
	return out, nil
}

func (m *Module) replayResult(ctx context.Context, c DelegatedCaller, log model.AuditLog) (DelegatedWriteResult, error) {
	if len(log.Items) == 0 && len(log.Replay) == 0 {
		if err := model.CheckSession(c.Session, c.Method.Capability); err != nil {
			return DelegatedWriteResult{}, err
		}
		return DelegatedWriteResult{}, replayReadError{fmt.Errorf("delegation：session 還能用，重送的稽核列 %s 卻沒有回應", log.ID)}
	}
	st, state, err := readStore(ctx, m.seller, c.Session.Target.StoreID)
	if err != nil {
		return DelegatedWriteResult{}, replayReadError{err}
	}
	if !state.Found {
		return DelegatedWriteResult{}, replayReadError{fmt.Errorf("delegation：重送的稽核列 %s 的店家 %d 不存在", log.ID, c.Session.Target.StoreID)}
	}
	out := DelegatedWriteResult{Store: st, AuditLogID: log.ID, Replayed: true, Items: log.Items, Snapshot: log.Replay}
	if log.ResourceID != nil {
		out.ResourceID = *log.ResourceID
	}
	if out.ResourceID == "" && len(out.Items) == 0 {
		return DelegatedWriteResult{}, replayReadError{fmt.Errorf("delegation：重送的稽核列 %s 沒有資源 ID", log.ID)}
	}
	return out, nil
}

func actorOf(in model.OperationAuditInput, c DelegatedCaller) *delegatedactor.Actor {
	return &delegatedactor.Actor{
		SessionID: c.Session.ID, AdminID: c.Session.Actor.AdminID, StoreID: c.Session.Target.StoreID,
		RequestID: in.RequestID, PayloadHash: in.PayloadHash,
		ResourceVersionBefore: in.ResourceVersionBefore, CorrelationID: in.CorrelationID, UserAgent: in.UserAgent,
	}
}

const auditNameRunes = 60

type postWrite struct {
	capability Capability
	action     AuditAction
}

var (
	postCreateWrite    = postWrite{CapabilityPostsWrite, AuditPostCreate}
	postUpdateWrite    = postWrite{CapabilityPostsWrite, AuditPostUpdate}
	postPublishWrite   = postWrite{CapabilityPostsPublish, AuditPostPublish}
	postUnpublishWrite = postWrite{CapabilityPostsPublish, AuditPostUnpublish}
	postScheduleWrite  = postWrite{CapabilityPostsPublish, AuditPostSchedule}
)

type WriteAudit struct {
	Capability Capability
	Action     AuditAction
}

type PostWriteAudit = WriteAudit

func PostWriteFor(e any) (PostWriteAudit, bool) {
	var w postWrite
	switch e.(type) {
	case social.PostCreated:
		w = postCreateWrite
	case social.PostUpdated:
		w = postUpdateWrite
	case social.PostPublished, social.PostPublishRepeated:
		w = postPublishWrite
	case social.PostUnpublished, social.PostUnpublishRepeated:
		w = postUnpublishWrite
	case social.PostScheduled:
		w = postScheduleWrite
	default:
		return PostWriteAudit{}, false
	}
	return PostWriteAudit{Capability: w.capability, Action: w.action}, true
}

func (m *Module) OnPostCreated(ctx context.Context, e social.PostCreated) error {
	return m.recordPostWrite(ctx, postCreateWrite, e.PostWritten)
}

func (m *Module) OnPostUpdated(ctx context.Context, e social.PostUpdated) error {
	return m.recordPostWrite(ctx, postUpdateWrite, e.PostWritten)
}

func (m *Module) OnPostUnpublished(ctx context.Context, e social.PostUnpublished) error {
	return m.recordPostWrite(ctx, postUnpublishWrite, e.PostWritten)
}

func (m *Module) OnPostScheduled(ctx context.Context, e social.PostScheduled) error {
	return m.recordPostWrite(ctx, postScheduleWrite, e.PostWritten)
}

func (m *Module) OnPostPublishRepeated(ctx context.Context, e social.PostPublishRepeated) error {
	return m.recordPostWrite(ctx, postPublishWrite, e.PostWritten)
}

func (m *Module) OnPostUnpublishRepeated(ctx context.Context, e social.PostUnpublishRepeated) error {
	return m.recordPostWrite(ctx, postUnpublishWrite, e.PostWritten)
}

func (m *Module) recordPostWrite(ctx context.Context, w postWrite, e social.PostWritten) error {
	a := e.Actor
	if a == nil {
		return nil
	}
	return m.recordPostWriteBy(ctx, w, a, e.PostID, e.StoreID, e.Preview, e.Version, e.Snapshot)
}

func (m *Module) recordPostWriteBy(ctx context.Context, w postWrite, a *delegatedactor.Actor, postID uuid.UUID, storeID int64, preview string, version int64, snapshot social.PostSnapshot) error {
	if err := m.checkWriteStore(ctx, "貼文", storeID, a); err != nil {
		return err
	}
	if snapshot.Post.ID != postID {
		return fmt.Errorf("delegation：貼文 %s 的寫入事件沒有帶寫入後的快照", postID)
	}
	snap, err := json.Marshal(snapshot)
	if err != nil {
		return fmt.Errorf("delegation：貼文 %s 的快照：%w", postID, err)
	}
	name := AuditName(preview)
	return m.audit.RecordOperation(ctx, m.writeAuditInput(w, ResourcePost, a, postID.String(), name),
		model.OperationOutcome{ResourceID: postID.String(), ResourceName: name, VersionAfter: version, Snapshot: snap})
}

var (
	productCreateWrite         = postWrite{CapabilityProductsWrite, AuditProductCreate}
	productUpdateWrite         = postWrite{CapabilityProductsWrite, AuditProductUpdate}
	productPublishWrite        = postWrite{CapabilityProductsPublish, AuditProductPublish}
	productUnpublishWrite      = postWrite{CapabilityProductsPublish, AuditProductUnpublish}
	productBatchUnpublishWrite = postWrite{CapabilityProductsPublish, AuditProductBatchUnpublish}
	productDraftWrite          = postWrite{CapabilityProductsPublish, AuditProductDraft}
	productDeleteWrite         = postWrite{CapabilityProductsDelete, AuditProductDelete}
	productStockAdjustWrite    = postWrite{CapabilityProductsWrite, AuditProductStockAdjust}
	productStockSetWrite       = postWrite{CapabilityProductsWrite, AuditProductStockSet}
)

func ProductWriteFor(e any) (WriteAudit, bool) {
	var w postWrite
	switch e.(type) {
	case catalog.ProductCreated:
		w = productCreateWrite
	case catalog.ProductUpdated:
		w = productUpdateWrite
	case catalog.ProductPublished, catalog.ProductPublishRepeated:
		w = productPublishWrite
	case catalog.ProductUnpublished, catalog.ProductUnpublishRepeated:
		w = productUnpublishWrite
	case catalog.ProductsUnpublished:
		w = productBatchUnpublishWrite
	case catalog.ProductDrafted, catalog.ProductDraftRepeated:
		w = productDraftWrite
	case catalog.ProductDeleted:
		w = productDeleteWrite
	case catalog.ProductStockAdjusted:
		w = productStockAdjustWrite
	case catalog.ProductStockSet:
		w = productStockSetWrite
	default:
		return WriteAudit{}, false
	}
	return WriteAudit{Capability: w.capability, Action: w.action}, true
}

func (m *Module) OnProductCreated(ctx context.Context, e catalog.ProductCreated) error {
	return m.recordProductWrite(ctx, productCreateWrite, e.ProductWritten)
}

func (m *Module) OnProductUpdated(ctx context.Context, e catalog.ProductUpdated) error {
	return m.recordProductWrite(ctx, productUpdateWrite, e.ProductWritten)
}

func (m *Module) OnProductPublished(ctx context.Context, e catalog.ProductPublished) error {
	return m.recordProductWrite(ctx, productPublishWrite, e.ProductWritten)
}

func (m *Module) OnProductUnpublished(ctx context.Context, e catalog.ProductUnpublished) error {
	return m.recordProductWrite(ctx, productUnpublishWrite, e.ProductWritten)
}

func (m *Module) OnProductPublishRepeated(ctx context.Context, e catalog.ProductPublishRepeated) error {
	return m.recordProductWrite(ctx, productPublishWrite, e.ProductWritten)
}

func (m *Module) OnProductUnpublishRepeated(ctx context.Context, e catalog.ProductUnpublishRepeated) error {
	return m.recordProductWrite(ctx, productUnpublishWrite, e.ProductWritten)
}

func (m *Module) OnProductDrafted(ctx context.Context, e catalog.ProductDrafted) error {
	return m.recordProductWrite(ctx, productDraftWrite, e.ProductWritten)
}

func (m *Module) OnProductDraftRepeated(ctx context.Context, e catalog.ProductDraftRepeated) error {
	return m.recordProductWrite(ctx, productDraftWrite, e.ProductWritten)
}

func (m *Module) OnProductDeleted(ctx context.Context, e catalog.ProductDeleted) error {
	return m.recordProductWrite(ctx, productDeleteWrite, e.ProductWritten)
}

func (m *Module) OnProductStockAdjusted(ctx context.Context, e catalog.ProductStockAdjusted) error {
	return m.recordProductWrite(ctx, productStockAdjustWrite, e.ProductWritten)
}

func (m *Module) OnProductStockSet(ctx context.Context, e catalog.ProductStockSet) error {
	return m.recordProductWrite(ctx, productStockSetWrite, e.ProductWritten)
}

func (m *Module) recordProductWrite(ctx context.Context, w postWrite, e catalog.ProductWritten) error {
	a := e.Actor
	if a == nil {
		return nil
	}
	if err := m.checkWriteStore(ctx, "商品", e.StoreID, a); err != nil {
		return err
	}
	if e.Snapshot.ID != e.ProductID {
		return fmt.Errorf("delegation：商品 %s 的寫入事件沒有帶寫入後的快照", e.ProductID)
	}
	snap, err := json.Marshal(e.Snapshot)
	if err != nil {
		return fmt.Errorf("delegation：商品 %s 的快照：%w", e.ProductID, err)
	}
	name := AuditName(e.Title)
	return m.audit.RecordOperation(ctx, m.writeAuditInput(w, ResourceProduct, a, e.ProductID.String(), name),
		model.OperationOutcome{ResourceID: e.ProductID.String(), ResourceName: name, VersionAfter: e.Version, Snapshot: snap})
}

func (m *Module) OnProductsUnpublished(ctx context.Context, e catalog.ProductsUnpublished) error {
	a := e.Actor
	if a == nil {
		return nil
	}
	if err := m.checkWriteStore(ctx, "商品", e.StoreID, a); err != nil {
		return err
	}
	items := make([]model.AuditItem, len(e.Items))
	for i, it := range e.Items {
		items[i] = model.AuditItem{ResourceID: it.ProductID.String(), ResourceName: AuditName(it.Title), VersionBefore: it.VersionBefore, VersionAfter: it.VersionAfter}
	}
	name := BatchResourceName(len(e.Items))
	return m.audit.RecordOperation(ctx, m.writeAuditInput(productBatchUnpublishWrite, ResourceProduct, a, "", name),
		model.OperationOutcome{ResourceName: name, Items: items})
}

func BatchResourceName(n int) string { return fmt.Sprintf("%d 項商品", n) }

func (m *Module) checkWriteStore(ctx context.Context, what string, storeID int64, a *delegatedactor.Actor) error {
	if storeID != a.StoreID {
		return fmt.Errorf("delegation：%s寫入事件的店家 %d 與代行者的店家 %d 不一致", what, storeID, a.StoreID)
	}
	_, err := m.operableStore(ctx, a.StoreID)
	return err
}

func AuditName(preview string) string {
	name := strings.TrimSpace(preview)
	if r := []rune(name); len(r) > auditNameRunes {
		name = string(r[:auditNameRunes])
	}
	return name
}

func (m *Module) writeAuditInput(w postWrite, rt AuditResourceType, a *delegatedactor.Actor, resourceID, name string) model.OperationAuditInput {
	return model.OperationAuditInput{
		SessionID: a.SessionID, Capability: w.capability, Action: w.action, ResourceType: rt,
		ResourceID: resourceID, ResourceName: name, ResourceVersionBefore: a.ResourceVersionBefore,
		RequestID: a.RequestID, CorrelationID: a.CorrelationID, UserAgent: a.UserAgent, PayloadHash: a.PayloadHash,
	}
}

const failureTimeout = 5 * time.Second

func (m *Module) recordFailure(ctx context.Context, c DelegatedCaller, w DelegatedWrite, cause error) {
	requestID := w.RequestID.String()
	if w.RequestID == (uuid.UUID{}) {
		requestID = c.CorrelationID
	}
	if requestID == "" {
		requestID = uuid.New().String()
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), failureTimeout)
	defer cancel()
	err := m.audit.RecordFailure(ctx, model.FailureAuditInput{
		Session: c.Session, Capability: c.Method.Capability, Action: c.Method.Action, ResourceType: c.Method.Resource,
		ResourceID: w.ResourceID, ResourceName: w.ResourceName, ResourceVersionBefore: w.Version,
		RequestID: requestID, CorrelationID: c.CorrelationID, UserAgent: c.UserAgent, Cause: cause,
	})
	if err != nil {
		logger := m.logger
		if logger == nil {
			logger = slog.Default()
		}
		logger.ErrorContext(ctx, "delegation：失敗的代行請求沒有寫進稽核", "session_id", c.Session.ID, "action", c.Method.Action, "err", err)
	}
}
