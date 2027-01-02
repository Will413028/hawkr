package moderation

import (
	"context"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type (
	AuthorityOrderKind               = sanction.AuthorityOrderKind
	AuthorityOrderState              = sanction.AuthorityOrderState
	AuthorityNoticeKind              = sanction.AuthorityNoticeKind
	HoldExtensionCause               = sanction.HoldExtensionCause
	StoreCoverage                    = sanction.StoreCoverage
	AuthorityOrderBlock              = sanction.AuthorityOrderBlock
	AuthorityNotice                  = sanction.AuthorityNotice
	AuthorityHoldExtension           = sanction.AuthorityHoldExtension
	AuthorityTargetStore             = sanction.AuthorityTargetStore
	AuthorityOrderTarget             = sanction.AuthorityOrderTarget
	AuthorityCompletion              = sanction.AuthorityCompletion
	AuthorityRevocation              = sanction.AuthorityRevocation
	AuthorityOrder                   = sanction.AuthorityOrder
	AuthorityOrderAvailability       = sanction.AuthorityOrderAvailability
	AdminAuthorityOrder              = sanction.AdminAuthorityOrder
	AuthorityTargetInput             = sanction.AuthorityTargetInput
	CreateAuthorityOrderInput        = sanction.CreateAuthorityOrderInput
	CreateAuthorityOrderResult       = sanction.CreateAuthorityOrderResult
	AuthorityNoticeInput             = sanction.AuthorityNoticeInput
	TargetNoticeInput                = sanction.TargetNoticeInput
	CompleteAuthorityOrderInput      = sanction.CompleteAuthorityOrderInput
	ExtendAuthorityOrderHoldInput    = sanction.ExtendAuthorityOrderHoldInput
	RevokeAuthorityOrderInput        = sanction.RevokeAuthorityOrderInput
	RevokeAuthorityOrderResult       = sanction.RevokeAuthorityOrderResult
	RecordAuthorityTargetNoticeInput = sanction.RecordAuthorityTargetNoticeInput
	AuthorityCursor                  = sanction.AuthorityCursor
	AuthorityOrderListInput          = sanction.AuthorityOrderListInput
	AdminAuthorityOrderPage          = sanction.AdminAuthorityOrderPage
)

const (
	AuthorityRestrictProduct         = sanction.AuthorityRestrictProduct
	AuthorityDataRequest             = sanction.AuthorityDataRequest
	AuthoritySuspendAccount          = sanction.AuthoritySuspendAccount
	AuthorityOther                   = sanction.AuthorityOther
	AuthorityStateOpen               = sanction.AuthorityStateOpen
	AuthorityStateCompleted          = sanction.AuthorityStateCompleted
	AuthorityStateRevoked            = sanction.AuthorityStateRevoked
	AuthorityNoticeNotified          = sanction.AuthorityNoticeNotified
	AuthorityNoticeWithheld          = sanction.AuthorityNoticeWithheld
	AuthorityNoticeMeasure           = sanction.AuthorityNoticeMeasure
	HoldExtensionAdmin               = sanction.HoldExtensionAdmin
	HoldExtensionDataProvided        = sanction.HoldExtensionDataProvided
	CoverageHeld                     = sanction.CoverageHeld
	CoveragePurgedBeforeRegistration = sanction.CoveragePurgedBeforeRegistration
	CoverageHoldEnded                = sanction.CoverageHoldEnded
	CoveragePurgedAfterHoldEnded     = sanction.CoveragePurgedAfterHoldEnded
	CoverageHoldReleasedByRevocation = sanction.CoverageHoldReleasedByRevocation
	AuthorityBlockRevoked            = sanction.AuthorityBlockRevoked
	AuthorityBlockCompleted          = sanction.AuthorityBlockCompleted
	AuthorityBlockNoticeNotWithheld  = sanction.AuthorityBlockNoticeNotWithheld
	MaxSourceAuthorityOrders         = sanction.MaxSourceAuthorityOrders
	MaxAuthorityTargets              = sanction.MaxAuthorityTargets
	MaxAuthorityTargetProducts       = sanction.MaxAuthorityTargetProducts
)

func AuthorityOrderKindValues() []AuthorityOrderKind { return sanction.AuthorityOrderKindValues() }

func AuthorityOrderStateValues() []AuthorityOrderState { return sanction.AuthorityOrderStateValues() }

func AuthorityNoticeKindValues() []AuthorityNoticeKind { return sanction.AuthorityNoticeKindValues() }

func HoldExtensionCauseValues() []HoldExtensionCause { return sanction.HoldExtensionCauseValues() }

func AuthorityOrderBlockValues() []AuthorityOrderBlock { return sanction.AuthorityOrderBlockValues() }

func DefaultAuthorityDue(kind AuthorityOrderKind) time.Duration {
	return sanction.DefaultAuthorityDue(kind)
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

func (m *Module) AuthorityOrder(ctx context.Context, id ids.AuthorityOrderID) (AdminAuthorityOrder, error) {
	return m.governance.AuthorityOrder(ctx, id)
}

func (m *Module) AuthorityOrders(ctx context.Context, in AuthorityOrderListInput) (AdminAuthorityOrderPage, error) {
	return m.governance.AuthorityOrders(ctx, in)
}
