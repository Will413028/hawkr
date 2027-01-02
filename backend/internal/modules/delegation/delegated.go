package delegation

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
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
}

func (m *Module) operableStore(ctx context.Context, storeID ids.StoreID) (seller.Store, error) {
	st, state, err := readStore(ctx, m.seller, storeID)
	switch {
	case err != nil:
		return seller.Store{}, err
	case !state.Found:
		return seller.Store{}, model.Deny(model.DenialStoreNotDelegable, text.DelegationStoreNotFound(uitext.LocaleFrom(ctx)))
	case state.Closed:
		return seller.Store{}, model.Deny(model.DenialStoreClosed, state.UnavailableText)
	case !state.Operable:
		return seller.Store{}, model.Deny(model.DenialStoreNotOperable, state.UnavailableText)
	}
	return st, nil
}

func (m *Module) AuthorizeDelegated(ctx context.Context, c DelegatedCaller) error {
	err := model.CheckSession(ctx, c.Session, c.Method.Capability)
	if err != nil {
		m.recordFailure(ctx, c, DelegatedWrite{}, err)
	}
	return err
}

type DelegatedReadTicket struct {
	issued     bool
	caller     DelegatedCaller
	resourceID string
}

type DelegatedWriteTicket struct {
	issued  bool
	caller  DelegatedCaller
	write   DelegatedWrite
	auditID ids.AdminAuditLogID
}

var errTicketNotIssued = errors.New("delegation：代行憑據不是由開始步驟產生的")

func auditsRead(c DelegatedCaller) bool {
	return c.Method.Action.IsRead() || c.Method.Action == model.AuditOrderPIIReveal
}

func (m *Module) BeginDelegatedRead(ctx context.Context, c DelegatedCaller, resourceID string) (DelegatedReadTicket, seller.Store, error) {
	err := model.CheckSession(ctx, c.Session, c.Method.Capability)
	var st seller.Store
	if err == nil {
		st, err = m.operableStore(ctx, c.Session.Target.StoreID)
	}
	if err != nil {
		m.recordFailure(ctx, c, DelegatedWrite{ResourceID: resourceID}, err)
		return DelegatedReadTicket{}, seller.Store{}, err
	}
	return DelegatedReadTicket{issued: true, caller: c, resourceID: resourceID}, st, nil
}

func (m *Module) CompleteDelegatedRead(ctx context.Context, t DelegatedReadTicket) error {
	if !t.issued {
		return errTicketNotIssued
	}
	if !auditsRead(t.caller) {
		return nil
	}
	return m.recordRead(ctx, t.caller, t.resourceID)
}

func (m *Module) FailDelegatedRead(ctx context.Context, t DelegatedReadTicket, cause error) error {
	if !t.issued {
		return errTicketNotIssued
	}
	if auditsRead(t.caller) {
		m.recordFailure(ctx, t.caller, DelegatedWrite{ResourceID: t.resourceID}, cause)
	}
	return nil
}

func (m *Module) recordRead(ctx context.Context, c DelegatedCaller, resourceID string) error {
	requestID := c.CorrelationID
	if requestID == "" {
		requestID = uuid.New().String()
	}
	in := model.OperationAuditInput{
		SessionID: c.Session.ID, Capability: c.Method.Capability, Action: c.Method.Action, ResourceType: c.Method.Resource, ResourceID: resourceID,
		RequestID: requestID, CorrelationID: c.CorrelationID, UserAgent: c.UserAgent,
	}
	err := m.audit.RecordOperation(ctx, in, model.OperationOutcome{})
	if err != nil {
		return fmt.Errorf("delegation：代行讀取沒有寫進稽核：%w", err)
	}
	return nil
}

func (m *Module) CheckDelegated(ctx context.Context, c DelegatedCaller) error {
	err := model.CheckSession(ctx, c.Session, c.Method.Capability)
	if err == nil {
		_, err = m.operableStore(ctx, c.Session.Target.StoreID)
	}
	return err
}

func (m *Module) BeginDelegatedWrite(ctx context.Context, c DelegatedCaller, w DelegatedWrite) (DelegatedWriteTicket, seller.Store, *delegatedactor.Actor, error) {
	if err := model.CheckSession(ctx, c.Session, c.Method.Capability); err != nil {
		return DelegatedWriteTicket{}, seller.Store{}, nil, err
	}
	st, err := m.operableStore(ctx, c.Session.Target.StoreID)
	if err != nil {
		return DelegatedWriteTicket{}, seller.Store{}, nil, err
	}
	in := auditInput(c, w)
	in.AuditID = ids.New[ids.AdminAuditLogID](m.newID)
	return DelegatedWriteTicket{issued: true, caller: c, write: w, auditID: in.AuditID}, st, actorOf(in, c), nil
}

func (m *Module) CompleteDelegatedWrite(ctx context.Context, t DelegatedWriteTicket) error {
	if !t.issued {
		return errTicketNotIssued
	}
	found, err := m.audit.SucceededOperationExists(ctx, t.auditID)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("delegation：代行寫入 %s 成功，卻沒有稽核列（不變式被破壞：資源模組沒發事件？）", t.write.RequestID.String())
	}
	return nil
}

func (m *Module) FailDelegatedWrite(ctx context.Context, t DelegatedWriteTicket, cause error) error {
	if !t.issued {
		return errTicketNotIssued
	}
	m.recordFailure(ctx, t.caller, t.write, cause)
	return nil
}

func (m *Module) RecordDelegatedFailure(ctx context.Context, c DelegatedCaller, w DelegatedWrite, cause error) {
	m.recordFailure(ctx, c, w, cause)
}

func (m *Module) RecordDelegatedReplay(ctx context.Context, c DelegatedCaller, w DelegatedWrite) error {
	ctx, cancel := detachedAuditContext(ctx)
	defer cancel()
	return m.audit.RecordReplay(ctx, auditInput(c, w))
}

func auditInput(c DelegatedCaller, w DelegatedWrite) model.OperationAuditInput {
	return model.OperationAuditInput{
		SessionID: c.Session.ID, Capability: c.Method.Capability, Action: c.Method.Action, ResourceType: c.Method.Resource,
		ResourceID: w.ResourceID, ResourceName: w.ResourceName, ResourceVersionBefore: w.Version,
		RequestID: w.RequestID.String(), CorrelationID: c.CorrelationID, UserAgent: c.UserAgent,
	}
}

func actorOf(in model.OperationAuditInput, c DelegatedCaller) *delegatedactor.Actor {
	return &delegatedactor.Actor{
		SessionID: c.Session.ID, AdminID: c.Session.Actor.AdminID, StoreID: c.Session.Target.StoreID,
		RequestID: in.RequestID, AuditID: in.AuditID,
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

	postUnscheduleWrite = postWrite{CapabilityPostsPublish, AuditPostScheduleCancel}
	postDeleteWrite     = postWrite{CapabilityPostsDelete, AuditPostDelete}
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
	case social.PostUnscheduled, social.PostUnscheduleRepeated:
		w = postUnscheduleWrite
	case social.PostDeleted:
		w = postDeleteWrite
	default:
		return PostWriteAudit{}, false
	}
	return PostWriteAudit{Capability: w.capability, Action: w.action}, true
}

var storeUpdateWrite = postWrite{CapabilityStorefrontWrite, AuditStorefrontUpdate}

var storefrontFieldLabels = map[string]string{
	"store_name": "店家名稱", "description": "店家介紹", "contact_phone": "聯絡電話",
	"contact_name": "聯絡人姓名", "contact_mobile": "聯絡人手機", "support_email": "客服電子信箱",
	"address": "地址", "prize": "獲獎紀錄", "website_url": "官方網站",
	"logo": "商店 Logo", "cover": "商店封面",
}

func StoreWriteFor(e any) (WriteAudit, bool) {
	switch e.(type) {
	case seller.StoreProfileUpdated, seller.StoreProfileUpdateRepeated:
		return WriteAudit{Capability: storeUpdateWrite.capability, Action: storeUpdateWrite.action}, true
	default:
		return WriteAudit{}, false
	}
}

func (m *Module) OnStoreProfileUpdated(ctx context.Context, e seller.StoreProfileUpdated) error {
	return m.recordStoreWrite(ctx, e.StoreProfileWritten)
}

func (m *Module) OnStoreProfileUpdateRepeated(ctx context.Context, e seller.StoreProfileUpdateRepeated) error {
	return m.recordStoreWrite(ctx, e.StoreProfileWritten)
}

func (m *Module) recordStoreWrite(ctx context.Context, e seller.StoreProfileWritten) error {
	a := e.Actor
	if a == nil {
		return nil
	}
	if err := m.checkWriteStore(ctx, "店面", e.StoreID, a); err != nil {
		return err
	}
	changed := make([]ChangedField, len(e.ChangedFields))
	for i, f := range e.ChangedFields {
		label, ok := storefrontFieldLabels[f]
		if !ok {
			return fmt.Errorf("delegation：店面欄位 %q 沒有稽核標籤", f)
		}
		changed[i] = ChangedField{Field: f, Label: label}
	}
	id, name := e.StoreID.String(), AuditName(e.StoreName)
	return m.audit.RecordOperation(ctx, m.writeAuditInput(storeUpdateWrite, ResourceStorefront, a, id, name),
		model.OperationOutcome{ResourceID: id, ResourceName: name, VersionAfter: e.Version, ChangedFields: changed})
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
	if e.ScheduledBy.Kind == social.ScheduleByDelegation {
		if err := m.enqueueScheduledPublish(ctx, e.ScheduleID, e.PublishAt); err != nil {
			return err
		}
	}
	return m.recordPostWrite(ctx, postScheduleWrite, e.PostWritten)
}

func (m *Module) OnPostUnscheduled(ctx context.Context, e social.PostUnscheduled) error {
	return m.recordPostWrite(ctx, postUnscheduleWrite, e.PostWritten)
}

func (m *Module) OnPostUnscheduleRepeated(ctx context.Context, e social.PostUnscheduleRepeated) error {
	return m.recordPostWrite(ctx, postUnscheduleWrite, e.PostWritten)
}

func (m *Module) OnPostDeleted(ctx context.Context, e social.PostDeleted) error {
	return m.recordPostWrite(ctx, postDeleteWrite, e.PostWritten)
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
	return m.recordPostWriteBy(ctx, w, a, e.PostID, e.StoreID, e.Preview, e.Version)
}

func (m *Module) recordPostWriteBy(ctx context.Context, w postWrite, a *delegatedactor.Actor, postID uuid.UUID, storeID ids.StoreID, preview string, version int64) error {
	if err := m.checkWriteStore(ctx, "貼文", storeID, a); err != nil {
		return err
	}
	name := AuditName(preview)
	return m.audit.RecordOperation(ctx, m.writeAuditInput(w, ResourcePost, a, postID.String(), name),
		model.OperationOutcome{ResourceID: postID.String(), ResourceName: name, VersionAfter: version})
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
	return m.recordProductWrite(ctx, productStockAdjustWrite, e.ProductWritten, stockChangedFields(e.StockChange)...)
}

func (m *Module) OnProductStockSet(ctx context.Context, e catalog.ProductStockSet) error {
	return m.recordProductWrite(ctx, productStockSetWrite, e.ProductWritten, stockChangedFields(e.StockChange)...)
}

func stockChangedFields(c catalog.StockChange) []ChangedField {
	return []ChangedField{
		{Field: "sku_id", Label: "規格", Before: c.SkuID.String(), After: c.SkuID.String()},
		{Field: "stock_quantity", Label: "庫存", Before: strconv.FormatInt(int64(c.QuantityBefore), 10), After: strconv.FormatInt(int64(c.QuantityAfter), 10)},
	}
}

func (m *Module) recordProductWrite(ctx context.Context, w postWrite, e catalog.ProductWritten, changed ...ChangedField) error {
	a := e.Actor
	if a == nil {
		return nil
	}
	if err := m.checkWriteStore(ctx, "商品", e.StoreID, a); err != nil {
		return err
	}
	name := AuditName(e.Title)
	return m.audit.RecordOperation(ctx, m.writeAuditInput(w, ResourceProduct, a, e.ProductID.String(), name),
		model.OperationOutcome{ResourceID: e.ProductID.String(), ResourceName: name, VersionAfter: e.Version, ChangedFields: changed})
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

var orderShipWrite = postWrite{CapabilityOrdersFulfill, AuditOrderShip}

func (m *Module) OnOrderShipped(ctx context.Context, e ordering.OrderShipped) error {
	a := e.Actor
	if a == nil {
		return nil
	}
	if err := m.checkWriteStore(ctx, "訂單", e.StoreID, a); err != nil {
		return err
	}
	return m.audit.RecordOperation(ctx, m.writeAuditInput(orderShipWrite, ResourceOrder, a, e.OrderNo, e.OrderNo),
		model.OperationOutcome{ResourceID: e.OrderNo, ResourceName: e.OrderNo})
}

var orderCancelWrite = postWrite{CapabilityOrdersRefund, AuditOrderCancel}

func (m *Module) OnOrderCancelled(ctx context.Context, e ordering.OrderCancelled) error {
	a := e.Actor
	if a == nil {
		return nil
	}
	if err := m.checkWriteStore(ctx, "訂單", e.StoreID, a); err != nil {
		return err
	}
	return m.audit.RecordOperation(ctx, m.writeAuditInput(orderCancelWrite, ResourceOrder, a, e.OrderNo, e.OrderNo),
		model.OperationOutcome{ResourceID: e.OrderNo, ResourceName: e.OrderNo, ChangedFields: []ChangedField{
			{Field: "cancel_reason", Label: "取消原因", After: e.Remark},
		}})
}

var orderRefundWrite = postWrite{CapabilityOrdersRefund, AuditOrderRefund}

func (m *Module) OnSellerRefundIssued(ctx context.Context, e ordering.SellerRefundIssued) error {
	a := e.Actor
	if a == nil {
		return nil
	}
	if err := m.checkWriteStore(ctx, "訂單", e.StoreID, a); err != nil {
		return err
	}
	return m.audit.RecordOperation(ctx, m.writeAuditInput(orderRefundWrite, ResourceOrder, a, e.OrderNo, e.OrderNo),
		model.OperationOutcome{ResourceID: e.OrderNo, ResourceName: e.OrderNo, ChangedFields: []ChangedField{
			{Field: "refund_reason", Label: "退款原因", After: e.Reason},
			{Field: "refund_amount", Label: "退款金額", After: strconv.FormatInt(e.Amount, 10)},
		}})
}

func BatchResourceName(n int) string { return fmt.Sprintf("%d 項商品", n) }

func (m *Module) checkWriteStore(ctx context.Context, what string, storeID ids.StoreID, a *delegatedactor.Actor) error {
	if storeID != a.StoreID {
		return fmt.Errorf("delegation：%s寫入事件的店家 %s 與代行者的店家 %s 不一致", what, storeID, a.StoreID)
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
		RequestID: a.RequestID, CorrelationID: a.CorrelationID, UserAgent: a.UserAgent,
		AuditID: a.AuditID,
	}
}

const failureTimeout = 5 * time.Second

func detachedAuditContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(db.WithoutTx(ctx)), failureTimeout)
}

func (m *Module) recordFailure(ctx context.Context, c DelegatedCaller, w DelegatedWrite, cause error) {
	requestID := w.RequestID.String()
	if w.RequestID == (uuid.UUID{}) {
		requestID = c.CorrelationID
	}
	if requestID == "" {
		requestID = uuid.New().String()
	}
	ctx, cancel := detachedAuditContext(ctx)
	defer cancel()
	err := m.audit.RecordFailure(ctx, model.FailureAuditInput{
		Session: c.Session, Capability: c.Method.Capability, Action: c.Method.Action, ResourceType: c.Method.Resource,
		ResourceID: w.ResourceID, ResourceName: w.ResourceName, ResourceVersionBefore: w.Version,
		RequestID: requestID, CorrelationID: c.CorrelationID, UserAgent: c.UserAgent, Cause: cause,
	})
	if err != nil {
		m.logger.ErrorContext(ctx, "delegation.failure_audit_failed", "delegation_session_id", c.Session.ID, "action", c.Method.Action, "error", err)
	}
}
