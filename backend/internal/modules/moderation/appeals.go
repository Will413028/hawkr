package moderation

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/buyermeasure"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

type (
	Enforcement             = buyermeasure.Enforcement
	EnforcementKind         = buyermeasure.EnforcementKind
	EnforcementState        = buyermeasure.EnforcementState
	EnforcementAppeal       = buyermeasure.EnforcementAppeal
	EnforcementCursor       = buyermeasure.EnforcementCursor
	EnforcementPage         = buyermeasure.EnforcementPage
	HiddenRef               = buyermeasure.HiddenRef
	SubmitEnforcementAppeal = buyermeasure.SubmitAppealInput
)

const (
	EnforcementWarning       = buyermeasure.EnforcementWarning
	EnforcementRestriction   = buyermeasure.EnforcementRestriction
	EnforcementSuspension    = buyermeasure.EnforcementSuspension
	EnforcementHiddenContent = buyermeasure.EnforcementHiddenContent
	EnforcementActive        = buyermeasure.EnforcementActive
	EnforcementEnded         = buyermeasure.EnforcementEnded
	EnforcementRevoked       = buyermeasure.EnforcementRevoked

	HideOwnerSocial = "SOCIAL"
	HideOwnerReview = "REVIEW"
	HideOwnerIM     = "IM"
)

func EnforcementKindValues() []EnforcementKind { return buyermeasure.EnforcementKindValues() }

func EnforcementStateValues() []EnforcementState { return buyermeasure.EnforcementStateValues() }

type DecideAppealResult struct {
	Measure *Measure
}

func (m *Module) Enforcements(ctx context.Context, buyerID int64, after *EnforcementCursor, size int32) (EnforcementPage, error) {
	return m.buyers.Enforcements(ctx, buyerID, after, size)
}

func (m *Module) Enforcement(ctx context.Context, buyerID int64, id uuid.UUID) (Enforcement, error) {
	return m.buyers.Enforcement(ctx, buyerID, id)
}

func (m *Module) SubmitEnforcementAppeal(ctx context.Context, in SubmitEnforcementAppeal) (Enforcement, error) {
	return m.buyers.SubmitAppeal(ctx, in)
}

func (m *Module) decideAppeal(ctx context.Context, in DecideAppealInput) (DecideAppealResult, error) {
	in, err := sanction.ValidateDecideAppeal(in)
	if err != nil {
		return DecideAppealResult{}, err
	}
	subject, err := m.buyers.AppealSubject(ctx, in.RequestID)
	if err != nil {
		return DecideAppealResult{}, err
	}
	switch {
	case subject.Hide:
		if in.RevokeFindings {
			return DecideAppealResult{}, buyermeasure.ErrRevokeFindingsFixed()
		}
		return DecideAppealResult{}, m.buyers.DecideHideAppeal(ctx, in, m.handle.RestoreHidden)
	case in.ExpectedVersion <= 0:
		return DecideAppealResult{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "expected version is required").On("ExpectedVersion")
	case subject.Buyer:
		if in.RevokeFindings {
			return DecideAppealResult{}, buyermeasure.ErrRevokeFindingsFixed()
		}
		if err := m.buyers.DecideAppeal(ctx, in); err != nil {
			return DecideAppealResult{}, err
		}
		out, found, err := m.buyers.View(ctx, subject.MeasureID)
		if err == nil && !found {
			err = errors.New("moderation：裁定後讀不到買家措施")
		}
		if err != nil {
			return DecideAppealResult{}, fmt.Errorf("moderation：讀取裁定後的措施：%w", err)
		}
		return DecideAppealResult{Measure: &out}, nil
	}
	out, err := m.measure.DecideAppeal(ctx, subject.MeasureID, in)
	if err != nil {
		return DecideAppealResult{}, err
	}
	return DecideAppealResult{Measure: &out}, nil
}
