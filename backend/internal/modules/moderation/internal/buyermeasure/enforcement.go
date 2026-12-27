package buyermeasure

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type EnforcementKind string

const (
	EnforcementWarning       = EnforcementKind(Warning)
	EnforcementRestriction   = EnforcementKind(Restriction)
	EnforcementSuspension    = EnforcementKind(Suspension)
	EnforcementHiddenContent = EnforcementKind("HIDDEN_CONTENT")
)

func EnforcementKindValues() []EnforcementKind {
	return []EnforcementKind{EnforcementWarning, EnforcementRestriction, EnforcementSuspension, EnforcementHiddenContent}
}

type EnforcementState string

const (
	EnforcementActive  EnforcementState = "ACTIVE"
	EnforcementEnded   EnforcementState = "ENDED"
	EnforcementRevoked EnforcementState = "REVOKED"
)

func EnforcementStateValues() []EnforcementState {
	return []EnforcementState{EnforcementActive, EnforcementEnded, EnforcementRevoked}
}

type HiddenRef struct {
	OwnerKind string
	HideID    uuid.UUID
}

type EnforcementAppeal struct {
	State          sanction.RequestState
	Reason         string
	SubmittedAt    time.Time
	DecisionReason string
	DecidedAt      *time.Time
}

type Enforcement struct {
	ID             uuid.UUID
	Kind           EnforcementKind
	Category       policy.Category
	Statement      string
	CreatedAt      time.Time
	EndsAt         *time.Time
	State          EnforcementState
	Appeal         *EnforcementAppeal
	CanAppeal      bool
	AppealDeadline time.Time
	Hidden         *HiddenRef
}

type EnforcementCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

func (c EnforcementCursor) Valid() bool {
	return !c.CreatedAt.IsZero() && c.ID != (uuid.UUID{})
}

type EnforcementPage struct {
	Items []Enforcement
	Next  *EnforcementCursor
}

const enforcementPageMax = 100

func (s *Service) Enforcements(ctx context.Context, buyerID int64, after *EnforcementCursor, size int32) (EnforcementPage, error) {
	if err := sanction.Positive(buyerID); err != nil {
		return EnforcementPage{}, err
	}
	if size <= 0 || size > enforcementPageMax {
		return EnforcementPage{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "page size is out of range").On("PageSize")
	}
	var out EnforcementPage
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		p := store.MyEnforcementsParams{BuyerID: buyerID, PageSize: size + 1}
		if after != nil {
			p.AfterID, p.AfterCreatedAt = &after.ID, &after.CreatedAt
		}
		rows, err := s.q(ctx).MyEnforcements(ctx, p)
		if err != nil {
			return fmt.Errorf("moderation：列出買家 %d 的處分：%w", buyerID, err)
		}
		more := len(rows) > int(size)
		if more {
			rows = rows[:size]
		}
		out.Items = make([]Enforcement, len(rows))
		for i, row := range rows {
			if out.Items[i], err = s.enforcement(ctx, buyerID, row.ID); err != nil {
				return err
			}
		}
		if more {
			last := rows[len(rows)-1]
			out.Next = &EnforcementCursor{CreatedAt: last.CreatedAt, ID: last.ID}
		}
		return nil
	})
	return out, err
}

func (s *Service) Enforcement(ctx context.Context, buyerID int64, id uuid.UUID) (Enforcement, error) {
	if err := sanction.Positive(buyerID); err != nil {
		return Enforcement{}, err
	}
	var out Enforcement
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.enforcement(ctx, buyerID, id)
		return err
	})
	return out, err
}

func (s *Service) enforcement(ctx context.Context, buyerID int64, id uuid.UUID) (Enforcement, error) {
	q := s.q(ctx)
	now := s.now()
	row, err := q.BuyerMeasureByID(ctx, id)
	switch {
	case err == nil:
		if *row.BuyerID != buyerID {
			return Enforcement{}, errEnforcementNotFound(ctx)
		}
		findings, err := q.BuyerMeasureViolations(ctx, id)
		if err != nil {
			return Enforcement{}, err
		}
		if len(findings) == 0 {
			return Enforcement{}, fmt.Errorf("moderation：買家措施 %s 沒有認定", id)
		}
		out := Enforcement{
			ID: row.ID, Kind: EnforcementKind(row.Kind), Category: policy.Category(findings[0].Category), Statement: row.Statement,
			CreatedAt: row.CreatedAt, EndsAt: row.EndsAt, State: EnforcementActive,
		}
		switch {
		case row.Status != statusEnforced:
			out.State = EnforcementRevoked
		case row.EndsAt != nil && !row.EndsAt.After(now):
			out.State = EnforcementEnded
		}
		requests, err := q.RequestsByMeasures(ctx, []uuid.UUID{id})
		if err != nil {
			return Enforcement{}, err
		}
		for _, r := range requests {
			if r.Kind == string(sanction.RequestKindAppeal) {
				out.Appeal = appealOf(r)
			}
		}
		return withAppealWindow(out, now), nil
	case !errors.Is(err, pgx.ErrNoRows):
		return Enforcement{}, err
	}
	finding, err := q.ViolationForHide(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Enforcement{}, errEnforcementNotFound(ctx)
	}
	if err != nil {
		return Enforcement{}, err
	}
	if finding.HideID == nil || finding.BuyerID == nil || *finding.BuyerID != buyerID {
		return Enforcement{}, errEnforcementNotFound(ctx)
	}
	out := Enforcement{
		ID: finding.ID, Kind: EnforcementHiddenContent, Category: policy.Category(finding.Category), CreatedAt: finding.CreatedAt,
		State: EnforcementActive, Hidden: &HiddenRef{OwnerKind: *finding.HideOwnerKind, HideID: *finding.HideID},
	}
	if finding.Status != string(sanction.ViolationStatusEnforced) {
		out.State = EnforcementRevoked
	}
	request, err := q.AppealOfHide(ctx, id)
	switch {
	case err == nil:
		out.Appeal = appealOf(request)
	case !errors.Is(err, pgx.ErrNoRows):
		return Enforcement{}, err
	}
	return withAppealWindow(out, now), nil
}

func withAppealWindow(e Enforcement, now time.Time) Enforcement {
	e.AppealDeadline = sanction.AppealDeadline("", e.CreatedAt, e.CreatedAt)
	e.CanAppeal = e.State != EnforcementRevoked && e.Appeal == nil && now.Before(e.AppealDeadline)
	return e
}

func appealOf(r store.ModerationMeasureRequest) *EnforcementAppeal {
	out := &EnforcementAppeal{State: sanction.RequestState(r.State), Reason: r.Reason, SubmittedAt: r.SubmittedAt, DecidedAt: r.DecidedAt}
	if r.DecisionReason != nil {
		out.DecisionReason = *r.DecisionReason
	}
	return out
}

func errEnforcementNotFound(ctx context.Context) error {
	return apperr.ForUser(apperr.KindNotFound, text.BuyerAppealNotFound(uitext.LocaleFrom(ctx)))
}
