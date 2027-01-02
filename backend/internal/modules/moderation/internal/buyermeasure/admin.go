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
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/view"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
)

func (s *Service) View(ctx context.Context, measureID ids.MeasureID) (sanction.Measure, bool, error) {
	var out sanction.Measure
	var found bool
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		row, err := q.BuyerMeasureByID(ctx, measureID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		findings, err := q.BuyerMeasureViolations(ctx, measureID.UUID())
		if err != nil {
			return err
		}
		revisions, err := q.MeasureRevisions(ctx, measureID)
		if err != nil {
			return fmt.Errorf("moderation：讀買家措施的版本：%w", err)
		}
		out, found = viewOf(row, s.now()), true
		if Kind(row.Kind) == Takedown {
			contents, err := q.MeasureContents(ctx, []uuid.UUID{measureID.UUID()})
			if err != nil {
				return fmt.Errorf("moderation：讀下架的內容：%w", err)
			}
			for _, c := range contents {
				content := sanction.MeasureContent{ContentRef: contentkind.ContentRef{Kind: contentkind.Kind(c.ContentKind), ID: c.ContentID}}
				if c.EvidenceOwnerKind != nil && c.EvidenceSnapshotID != nil {
					content.EvidenceRef = &contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerKind(*c.EvidenceOwnerKind), SnapshotID: *c.EvidenceSnapshotID}
				}
				out.Contents = append(out.Contents, content)
			}
		}
		requests, err := q.RequestsByMeasures(ctx, []uuid.UUID{measureID.UUID()})
		if err != nil {
			return fmt.Errorf("moderation：讀買家措施的申覆：%w", err)
		}
		var pending []ids.MeasureRequestID
		for _, r := range requests {
			out.Requests = append(out.Requests, view.Request(r))
			if r.State == string(sanction.RequestPending) {
				pending = append(pending, r.ID)
			}
		}
		if len(pending) > 0 {
			due, err := q.ReviewMeasureAppealByIDs(ctx, store.ReviewMeasureAppealByIDsParams{At: s.now(), Ids: ids.UUIDs(pending)})
			if err != nil {
				return fmt.Errorf("moderation：讀申覆的裁定期限：%w", err)
			}
			for _, d := range due {
				for i := range out.Requests {
					if out.Requests[i].ID.UUID() == d.RequestID {
						out.Requests[i].DecideDeadline = &seller.Deadline{Start: d.StartAt, Due: d.DueAt}
					}
				}
			}
		}
		for _, f := range findings {
			out.Findings = append(out.Findings, findingOf(f))
		}
		for _, r := range revisions {
			out.Revisions = append(out.Revisions, sanction.MeasureRevision{
				Revision: r.Revision, Statement: r.Statement, EndsAt: r.EndsAt, CreatedAt: r.CreatedAt,
				Author: sanction.ActorOf(r.AdminID, r.SystemCause),
			})
		}
		return nil
	})
	return out, found, err
}

func viewOf(row store.ModerationMeasure, now time.Time) sanction.Measure {
	out := sanction.Measure{
		ID: row.ID, BuyerID: *row.BuyerID, AccountID: row.AccountID, Kind: sanction.MeasureKind(row.Kind), Basis: seller.MeasureBasis(row.Basis),
		Statement: row.Statement, Status: sanction.MeasureStatus(row.Status), Version: row.Version, CurrentRevision: row.CurrentRevision,
		StartsAt: row.StartsAt, EndsAt: row.EndsAt, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, ReadAt: now,
		Creator: sanction.ActorOf(row.CreatedByAdminID, row.SystemCause), RevokedAt: row.RevokedAt,
		RevokedBy: sanction.ActorOf(row.RevokedByAdminID, row.RevokedBySystemCause),
	}
	if row.RevokedReason != nil {
		reason := sanction.RevokeReason(*row.RevokedReason)
		out.RevokedReason = &reason
	}
	switch {
	case out.Status == sanction.MeasureStatusRevoked:
		out.State = sanction.StateRevoked
	case Kind(row.Kind).recordOnly():
		out.State = sanction.StateIssued
	case row.EndsAt != nil && !row.EndsAt.After(now):
		out.State = sanction.StateEnded
	default:
		out.State = sanction.StateActive
	}
	return out
}

func findingOf(row store.ModerationViolation) sanction.Violation {
	out := sanction.Violation{
		ID: row.ID, AccountID: row.AccountID, Category: policy.Category(row.Category), Severity: sanction.Severity(row.Severity),
		Status: sanction.ViolationStatus(row.Status), OriginMeasureID: row.OriginMeasureID, CreatedByAdminID: row.CreatedByAdminID,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, RevokedAt: row.RevokedAt,
		RevokedBy: sanction.ActorOf(row.RevokedByAdminID, row.RevokedBySystemCause),
	}
	if row.RevokedReason != nil {
		reason := sanction.RevokeReason(*row.RevokedReason)
		out.RevokedReason = &reason
	}
	return out
}

func (s *Service) AdminUpdate(ctx context.Context, in sanction.UpdateMeasureInput, current sanction.Measure) (sanction.Measure, error) {
	if in.Statement != nil && trimtext.Trim(*in.Statement) != current.Statement {
		return sanction.Measure{}, apperr.ForUser(apperr.KindInvalidInput, text.ActionUnavailableBuyerStatementFixed()).On("Statement")
	}
	if !in.ChangeEndsAt {
		if in.ExpectedVersion != current.Version {
			return sanction.Measure{}, errVersion()
		}
		return current, nil
	}
	if _, err := s.Update(ctx, UpdateInput{
		Actor: adminaudit.Actor{AdminID: in.AdminID, Action: in.Action}, MeasureID: in.MeasureID, ExpectedVersion: in.ExpectedVersion,
		Period: Period{EndsAt: in.EndsAt, UntilLifted: in.EndsAt == nil},
	}); err != nil {
		return sanction.Measure{}, err
	}
	out, _, err := s.View(ctx, in.MeasureID)
	return out, err
}

func (s *Service) AdminRevoke(ctx context.Context, in sanction.RevokeMeasureInput) (sanction.Measure, error) {
	if in.RevokeFindings {
		return sanction.Measure{}, ErrRevokeFindingsFixed()
	}
	if _, err := s.Revoke(ctx, RevokeInput{
		Actor: adminaudit.Actor{AdminID: in.AdminID, Action: in.Action}, MeasureID: in.MeasureID, ExpectedVersion: in.ExpectedVersion, Reason: in.Reason,
	}); err != nil {
		return sanction.Measure{}, err
	}
	out, _, err := s.View(ctx, in.MeasureID)
	return out, err
}
