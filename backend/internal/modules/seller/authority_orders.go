package seller

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
)

type (
	AuthorityOrderKind = model.AuthorityOrderKind

	AuthorityOrderState = model.AuthorityOrderState

	AuthorityNoticeKind = model.AuthorityNoticeKind

	HoldExtensionCause = model.HoldExtensionCause

	StoreCoverage = model.StoreCoverage

	AuthorityOrderBlock = model.AuthorityOrderBlock

	AuthorityNotice = model.AuthorityNotice

	AuthorityHoldExtension = model.AuthorityHoldExtension

	AuthorityTargetStore = model.AuthorityTargetStore

	AuthorityOrderTarget = model.AuthorityOrderTarget

	AuthorityCompletion = model.AuthorityCompletion

	AuthorityRevocation = model.AuthorityRevocation

	TerminationTarget = model.TerminationTarget

	AuthorityOrder = model.AuthorityOrder

	AuthorityOrderAvailability = model.AuthorityOrderAvailability

	AdminAuthorityOrder = model.AdminAuthorityOrder

	AuthorityTargetInput = model.AuthorityTargetInput

	CreateAuthorityOrderInput = model.CreateAuthorityOrderInput

	CreateAuthorityOrderResult = model.CreateAuthorityOrderResult

	AuthorityNoticeInput = model.AuthorityNoticeInput

	TargetNoticeInput = model.TargetNoticeInput

	CompleteAuthorityOrderInput = model.CompleteAuthorityOrderInput

	ExtendAuthorityOrderHoldInput = model.ExtendAuthorityOrderHoldInput

	RevokeAuthorityOrderInput = model.RevokeAuthorityOrderInput

	RevokeAuthorityOrderResult = model.RevokeAuthorityOrderResult

	RecordAuthorityTargetNoticeInput = model.RecordAuthorityTargetNoticeInput

	AuthorityCursor = model.AuthorityCursor

	AuthorityOrderListInput = model.AuthorityOrderListInput

	AdminAuthorityOrderPage = model.AdminAuthorityOrderPage
)

const (
	AuthorityRestrictProduct = model.AuthorityRestrictProduct
	AuthorityDataRequest     = model.AuthorityDataRequest
	AuthoritySuspendAccount  = model.AuthoritySuspendAccount
	AuthorityOther           = model.AuthorityOther

	AuthorityStateOpen      = model.AuthorityStateOpen
	AuthorityStateCompleted = model.AuthorityStateCompleted
	AuthorityStateRevoked   = model.AuthorityStateRevoked

	AuthorityNoticeNotified = model.AuthorityNoticeNotified
	AuthorityNoticeWithheld = model.AuthorityNoticeWithheld
	AuthorityNoticeMeasure  = model.AuthorityNoticeMeasure

	HoldExtensionAdmin        = model.HoldExtensionAdmin
	HoldExtensionDataProvided = model.HoldExtensionDataProvided

	CoverageHeld                     = model.CoverageHeld
	CoveragePurgedBeforeRegistration = model.CoveragePurgedBeforeRegistration
	CoverageHoldEnded                = model.CoverageHoldEnded
	CoveragePurgedAfterHoldEnded     = model.CoveragePurgedAfterHoldEnded
	CoverageHoldReleasedByRevocation = model.CoverageHoldReleasedByRevocation

	AuthorityBlockRevoked           = model.AuthorityBlockRevoked
	AuthorityBlockCompleted         = model.AuthorityBlockCompleted
	AuthorityBlockNoticeNotWithheld = model.AuthorityBlockNoticeNotWithheld

	MaxSourceAuthorityOrders = model.MaxSourceAuthorityOrders

	MaxAuthorityTargets        = model.MaxAuthorityTargets
	MaxAuthorityTargetProducts = model.MaxAuthorityTargetProducts
)

func AuthorityOrderKindValues() []AuthorityOrderKind { return model.AuthorityOrderKindValues() }

func AuthorityOrderStateValues() []AuthorityOrderState { return model.AuthorityOrderStateValues() }

func AuthorityNoticeKindValues() []AuthorityNoticeKind { return model.AuthorityNoticeKindValues() }

func HoldExtensionCauseValues() []HoldExtensionCause { return model.HoldExtensionCauseValues() }

func AuthorityOrderBlockValues() []AuthorityOrderBlock { return model.AuthorityOrderBlockValues() }

func DefaultAuthorityDue(kind AuthorityOrderKind) time.Duration {
	return model.DefaultAuthorityDue(kind)
}

func (m *Module) CreateAuthorityOrder(ctx context.Context, in CreateAuthorityOrderInput) (CreateAuthorityOrderResult, error) {
	return m.governance.CreateAuthorityOrder(ctx, in)
}

func (m *Module) CompleteAuthorityOrder(ctx context.Context, in CompleteAuthorityOrderInput) (AdminAuthorityOrder, error) {
	return m.governance.CompleteAuthorityOrder(ctx, in)
}

func (m *Module) ExtendAuthorityOrderHold(ctx context.Context, in ExtendAuthorityOrderHoldInput) (AdminAuthorityOrder, error) {
	return m.governance.ExtendAuthorityOrderHold(ctx, in)
}

func (m *Module) RecordAuthorityTargetNotice(ctx context.Context, in RecordAuthorityTargetNoticeInput) (AdminAuthorityOrder, error) {
	return m.governance.RecordAuthorityTargetNotice(ctx, in)
}

func (m *Module) RevokeAuthorityOrder(ctx context.Context, in RevokeAuthorityOrderInput) (RevokeAuthorityOrderResult, error) {
	return m.governance.RevokeAuthorityOrder(ctx, in)
}

func (m *Module) RecordAuthorityOrderMissingEvidence(ctx context.Context, orderID uuid.UUID, productIDs []uuid.UUID) error {
	return m.governance.RecordAuthorityOrderMissingEvidence(ctx, orderID, productIDs)
}

func (m *Module) AuthorityOrder(ctx context.Context, id uuid.UUID) (AdminAuthorityOrder, error) {
	return m.governance.AuthorityOrder(ctx, id)
}

func (m *Module) AuthorityOrders(ctx context.Context, in AuthorityOrderListInput) (AdminAuthorityOrderPage, error) {
	return m.governance.AuthorityOrders(ctx, in)
}
