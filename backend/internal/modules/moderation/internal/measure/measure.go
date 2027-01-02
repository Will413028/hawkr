package measure

import (
	"context"
	"errors"
	"log/slog"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/retain"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Identity interface {
	LockAccount(context.Context, ids.AccountID) (bool, error)
}

type LinkedIdentities interface {
	LinkedAccountHits(ctx context.Context, at time.Time, measureID ids.MeasureID, exceptAccountID ids.AccountID, accountID *ids.AccountID) ([]seller.LinkedHit, error)
}

type Content interface {
	ApplyTakedown(context.Context, contentaction.Takedown) (map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef, error)
	Release(context.Context, []contentaction.Release, []contentaction.ReviewClosing, []contentaction.ReviewOpening) error
	OpenMatchReview(context.Context, contentaction.ReviewOpening) error
	CloseMatchReview(context.Context, contentaction.ReviewClosing) error
	RegisterViolatingImages(context.Context, contentaction.SampleRegistration) (int, error)
	MatchContent(context.Context, contentkind.ContentRef, []ids.BankEntryID) (contentmatch.ContentHit, error)
	FreezeMatched(context.Context, contentkind.ContentRef, string) (contentkind.EvidenceSnapshotRef, bool, error)
	SnapshotPrints(context.Context, contentkind.EvidenceSnapshotRef, contentkind.ContentRef, ids.StoreID) ([]contentaction.ImagePrint, error)
}

type Calendar interface {
	Load(context.Context) (*bizcalendar.Calendar, error)
}

type ContentMatch interface {
	RecordMatchEvent(context.Context, contentmatch.MatchEventInput) (contentmatch.MatchEvent, error)
	UpdateMeasureEndsAt(context.Context, ids.MeasureID, int32, *time.Time) (int64, error)
	EndMeasure(context.Context, ids.MeasureID, time.Time) (int64, error)
	RevokeMeasure(context.Context, ids.MeasureID) (int64, error)
	MatchEventsByEntryMeasure(context.Context, ids.MeasureID) ([]contentmatch.MatchEvent, error)
	MatchEventByID(context.Context, ids.MatchEventID) (contentmatch.MatchEvent, error)
	RecordRelease(context.Context, ids.MatchEventID) error
	SampleScope(context.Context, ids.MeasureID) (contentmatch.SampleScope, error)
	SampleActive(context.Context, ids.BankEntryID) (bool, error)
	SameImageSamples(context.Context, contentmatch.MatchEvent, []ids.AccountID) (contentmatch.SameImageSamples, error)
	SamplesDisabledBy(context.Context, ids.MatchCorrectionID) ([]contentmatch.Sample, error)
	SampleIDsOfMeasures(context.Context, []ids.MeasureID) ([]ids.BankEntryID, error)
	DisabledSamplesOfContent(context.Context, ids.MeasureID, contentkind.ContentRef) ([]contentmatch.Sample, error)
	DisableSamples(context.Context, []ids.BankEntryID, ids.MatchCorrectionID) (int64, error)
	EnableSamples(context.Context, ids.MatchCorrectionID) ([]ids.MeasureID, error)
	RecordClearance(context.Context, contentmatch.Clearance) error
	WithdrawClearance(context.Context, ids.ImageClearanceID, ids.AdminID) error
	PriorClearances(context.Context, ids.AccountID) ([]contentmatch.PriorClearance, error)
}

type Deps struct {
	DB           *db.DB
	Events       *events.Bus
	Jobs         jobs.Enqueuer
	Media        sanction.Media
	Identity     Identity
	Linked       LinkedIdentities
	Stores       *seller.Module
	Now          func() time.Time
	Calendar     Calendar
	ContentMatch ContentMatch
	Audit        *adminaudit.Log
	Payment      StoreClosures
	Content      Content
	Preservation *preservation.Module
	Logger       *slog.Logger
}

type StoreClosures interface {
	LockStoreClosures(context.Context, []ids.StoreID) error
}

type Service struct {
	d      Deps
	pres   *preservation.Module
	retain *retain.Retainer
	hooks  requestHooks
}

func New(d Deps) *Service {
	required.Deps("measure.New", map[string]bool{"Logger": d.Logger == nil})
	return &Service{d: d, pres: d.Preservation, retain: retain.New(d.DB, d.Now, d.Preservation)}
}

func (s *Service) now() time.Time { return s.d.Now().UTC().Truncate(time.Microsecond) }

func errMeasureNotFound(ctx context.Context) error {
	return apperr.ForUser(apperr.KindNotFound, text.MeasureNotFound(uitext.LocaleFrom(ctx)))
}

func measureReadError(ctx context.Context, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return errMeasureNotFound(ctx)
	}
	return err
}

func errMeasureVersion() error {
	return apperr.DeveloperOnly(apperr.KindVersionConflict, "measure was modified")
}

func pageSize(size int32) (int32, error) { return pagination.PageSize(size, 20, 100) }

func atMicrosecond(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := t.UTC().Truncate(time.Microsecond)
	return &v
}

type detail int

const (
	detailList detail = iota
	detailAdmin
)

func (s *Service) hydrate(ctx context.Context, q *store.Queries, rows []store.ModerationMeasure, level detail, now time.Time) ([]sanction.Measure, error) {
	out := make([]sanction.Measure, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	idList := make([]ids.MeasureID, len(rows))
	index := make(map[ids.MeasureID]int, len(rows))
	for i, row := range rows {
		out[i] = toMeasure(row, now)
		idList[i] = row.ID
		index[row.ID] = i
	}
	storeIDs := make([]ids.StoreID, 0, len(rows))
	seen := make(map[ids.StoreID]bool, len(rows))
	for _, row := range rows {
		if row.StoreID != nil && !seen[*row.StoreID] {
			seen[*row.StoreID] = true
			storeIDs = append(storeIDs, *row.StoreID)
		}
	}
	stores, err := s.d.Stores.StoreStandings(ctx, storeIDs)
	if err != nil {
		return nil, err
	}
	for i, row := range rows {
		if row.StoreID != nil {
			out[i].StoreName = stores[*row.StoreID].Name
		}
	}
	findings, err := q.MeasureFindings(ctx, ids.UUIDs(idList))
	if err != nil {
		return nil, err
	}
	findingRows := make([]store.ModerationViolation, len(findings))
	for i, f := range findings {
		findingRows[i] = f.ModerationViolation
	}
	violations, err := toViolations(ctx, q, findingRows)
	if err != nil {
		return nil, err
	}
	for i, f := range findings {
		at := index[f.MeasureID]
		out[at].Findings = append(out[at].Findings, violations[i])
	}
	if err := loadContents(ctx, q, out, index); err != nil {
		return nil, err
	}
	requests, err := q.RequestsByMeasures(ctx, ids.UUIDs(idList))
	if err != nil {
		return nil, err
	}
	evidence := map[ids.MeasureRequestID][]sanction.Evidence{}
	if level == detailAdmin && len(requests) > 0 {
		requestIDs := make([]ids.MeasureRequestID, len(requests))
		for i, r := range requests {
			requestIDs[i] = r.ID
		}
		rows, err := q.RequestsEvidence(ctx, ids.UUIDs(requestIDs))
		if err != nil {
			return nil, err
		}
		for _, e := range rows {
			evidence[e.RequestID] = append(evidence[e.RequestID], sanction.Evidence{AssetID: e.AssetID, ObjectKey: e.ObjectKey})
		}
	}
	for _, r := range requests {
		i := index[r.MeasureID]
		request := toRequest(r)
		if !out[i].BuyerID.IsZero() && request.Decider != nil && request.Decider.SystemCause != nil {
			cause := sanction.MeasureSystemCauseAccountDeleted
			request.Decider = &sanction.MeasureActor{SystemCause: &cause}
		}
		if request.CloseCause != nil && *request.CloseCause == sanction.CloseCauseRevoked && request.Decider == nil {
			request.Decider = &out[i].RevokedBy
		}
		if level == detailAdmin {
			request.Evidence = evidence[r.ID]
			if request.Evidence == nil {
				request.Evidence = []sanction.Evidence{}
			}
		}
		out[i].Requests = append(out[i].Requests, request)
	}
	if err := loadDeadlines(ctx, q, out, now); err != nil {
		return nil, err
	}
	if level == detailAdmin {
		for i, row := range rows {
			revisions, err := q.MeasureRevisions(ctx, row.ID)
			if err != nil {
				return nil, err
			}
			out[i].Revisions = make([]sanction.MeasureRevision, len(revisions))
			for j, r := range revisions {
				out[i].Revisions[j] = sanction.MeasureRevision{
					Revision: r.Revision, Statement: r.Statement, EndsAt: r.EndsAt, Author: sanction.ActorOf(r.AdminID, r.SystemCause), CreatedAt: r.CreatedAt,
				}
			}
		}
	}
	return out, nil
}

func loadContents(ctx context.Context, q *store.Queries, measures []sanction.Measure, index map[ids.MeasureID]int) error {
	var idList []ids.MeasureID
	for _, m := range measures {
		if m.Kind == sanction.MeasureContentTakedown {
			idList = append(idList, m.ID)
		}
	}
	if len(idList) == 0 {
		return nil
	}
	rows, err := q.MeasureContents(ctx, ids.UUIDs(idList))
	if err != nil {
		return err
	}
	for _, r := range rows {
		i := index[r.MeasureID]
		var evidenceRef *contentkind.EvidenceSnapshotRef
		if r.EvidenceOwnerKind != nil && r.EvidenceSnapshotID != nil {
			evidenceRef = &contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerKind(*r.EvidenceOwnerKind), SnapshotID: *r.EvidenceSnapshotID}
		}
		measures[i].Contents = append(measures[i].Contents, sanction.MeasureContent{
			ContentRef: contentkind.ContentRef{Kind: contentkind.Kind(r.ContentKind), ID: r.ContentID}, EvidenceRef: evidenceRef,
		})
	}
	return nil
}

func (s *Service) read(ctx context.Context, q *store.Queries, id ids.MeasureID, level detail, now time.Time) (sanction.Measure, error) {
	row, err := q.MeasureByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return sanction.Measure{}, errMeasureNotFound(ctx)
	}
	if err != nil {
		return sanction.Measure{}, err
	}
	return s.readRow(ctx, q, row, level, now)
}

func (s *Service) readRow(ctx context.Context, q *store.Queries, row store.ModerationMeasure, level detail, now time.Time) (sanction.Measure, error) {
	measures, err := s.hydrate(ctx, q, []store.ModerationMeasure{row}, level, now)
	if err != nil {
		return sanction.Measure{}, err
	}
	return measures[0], nil
}

func toMeasure(row store.ModerationMeasure, now time.Time) sanction.Measure {
	m := sanction.Measure{
		ID: row.ID, AccountID: row.AccountID, StoreID: deref(row.StoreID), BuyerID: deref(row.BuyerID), Kind: sanction.MeasureKind(row.Kind), Basis: seller.MeasureBasis(row.Basis),
		ReviewBy: row.ReviewBy, Status: sanction.MeasureStatus(row.Status), Version: row.Version, CurrentRevision: row.CurrentRevision,
		Creator: sanction.ActorOf(row.CreatedByAdminID, row.SystemCause), AutomatedDetection: row.AutomatedDetection,
		AutomatedDecision: sanction.AutomatedDecision(row.AutomatedDecision), CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		RevokedBy: sanction.ActorOf(row.RevokedByAdminID, row.RevokedBySystemCause), RevokedAt: row.RevokedAt,
		RevokedCascadeFromMeasureID: row.RevokedCascadeFromMeasureID,
		Statement:                   row.Statement, StartsAt: row.StartsAt, EndsAt: row.EndsAt, DerivedFromMeasureID: row.DerivedFromMeasureID,
		CancelUnshippedOrders: row.CancelUnshippedOrders,
	}
	if row.Derivation != nil {
		derivation := sanction.MeasureDerivation(*row.Derivation)
		m.Derivation = &derivation
	}
	if row.TerminationGround != nil {
		ground := seller.TerminationGround(*row.TerminationGround)
		m.TerminationGround = &ground
	}
	if row.RiskGround != nil {
		ground := seller.RiskGround(*row.RiskGround)
		m.RiskGround = &ground
	}
	if row.RevokedReason != nil {
		reason := sanction.RevokeReason(*row.RevokedReason)
		m.RevokedReason = &reason
	}
	m.State = sanction.StateOf(m.Status, m.Kind, m.StartsAt, m.EndsAt, now)
	m.ReadAt = now
	return m
}

func toViolations(ctx context.Context, q *store.Queries, rows []store.ModerationViolation) ([]sanction.Violation, error) {
	out := make([]sanction.Violation, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	idList := make([]uuid.UUID, len(rows))
	for i, row := range rows {
		idList[i] = row.ID
	}
	for i, row := range rows {
		out[i] = toViolation(row)
	}
	return out, nil
}

func toViolation(row store.ModerationViolation) sanction.Violation {
	v := sanction.Violation{
		ID: row.ID, StoreID: deref(row.StoreID), AccountID: row.AccountID, CaseID: row.CaseID,
		Category: policy.Category(row.Category), Severity: sanction.Severity(row.Severity), Status: sanction.ViolationStatus(row.Status),
		OriginMeasureID: row.OriginMeasureID, CreatedByAdminID: row.CreatedByAdminID, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		RevokedBy: sanction.ActorOf(row.RevokedByAdminID, row.RevokedBySystemCause), RevokedAt: row.RevokedAt,
		RevokedCascadeFromMeasureID: row.RevokedCascadeFromMeasureID,
	}
	if row.EscalatedFrom != nil {
		from := sanction.Severity(*row.EscalatedFrom)
		v.EscalatedFrom = &from
	}
	if row.RevokedReason != nil {
		reason := sanction.RevokeReason(*row.RevokedReason)
		v.RevokedReason = &reason
	}
	return v
}

func toRequest(row store.ModerationMeasureRequest) sanction.MeasureRequest {
	r := sanction.MeasureRequest{
		ID: row.ID, Kind: sanction.RequestKind(row.Kind), State: sanction.RequestState(row.State), Reason: row.Reason, Revision: row.Revision,
		SubmittedAt: row.SubmittedAt, DecisionReason: row.DecisionReason, DecidedAt: row.DecidedAt,
	}
	if row.DecidedByAdminID != nil {
		r.Decider = &sanction.MeasureActor{AdminID: row.DecidedByAdminID}
	}
	if row.CloseCause != nil {
		cause := sanction.RequestCloseCause(*row.CloseCause)
		r.CloseCause = &cause
		if cause == sanction.CloseCauseEnded && row.DecidedByAdminID == nil {
			systemCause := sanction.MeasureSystemCauseMeasureEnded
			r.Decider = &sanction.MeasureActor{SystemCause: &systemCause}
		}
	}
	return r
}

func (s *Service) Measure(ctx context.Context, measureID ids.MeasureID) (sanction.Measure, error) {
	var result sanction.Measure
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		row, err := q.MeasureByID(ctx, measureID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errMeasureNotFound(ctx)
		}
		if err != nil {
			return err
		}
		if result, err = s.readRow(ctx, q, row, detailAdmin, s.now()); err != nil {
			return err
		}
		result.LinkedAccounts, err = s.linkedAccounts(ctx, q, row)
		return err
	})
	return result, err
}

func (s *Service) Current(ctx context.Context, measureID ids.MeasureID) (sanction.Measure, error) {
	var result sanction.Measure
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		var err error
		result, err = s.read(ctx, store.New(s.d.DB.Conn(ctx)), measureID, detailList, s.now())
		return err
	})
	return result, err
}

func (s *Service) AccountMeasure(ctx context.Context, accountID ids.AccountID, measureID ids.MeasureID) (sanction.Measure, error) {
	if err := sanction.NonNil(accountID); err != nil {
		return sanction.Measure{}, err
	}
	var result sanction.Measure
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		row, err := q.MeasureByID(ctx, measureID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.AccountID != accountID) {
			return errMeasureNotFound(ctx)
		}
		if err != nil {
			return err
		}
		result, err = s.readRow(ctx, q, row, detailList, s.now())
		return err
	})
	return result, err
}

func (s *Service) lockMeasure(ctx context.Context, q *store.Queries, measureID ids.MeasureID) (seller.StoreStanding, store.ModerationMeasure, error) {
	current, err := q.MeasureByID(ctx, measureID)
	if errors.Is(err, pgx.ErrNoRows) {
		return seller.StoreStanding{}, current, errMeasureNotFound(ctx)
	}
	if err != nil {
		return seller.StoreStanding{}, current, err
	}
	locked, err := s.d.Stores.LockStoreAccount(ctx, *current.StoreID)
	if err != nil {
		return locked, current, err
	}
	current, err = q.MeasureByID(ctx, measureID)
	return locked, current, err
}

func loadDeadlines(ctx context.Context, q *store.Queries, measures []sanction.Measure, now time.Time) error {
	var dueMeasureIDs []ids.MeasureID
	var appealIDs, liftIDs []ids.MeasureRequestID
	for _, m := range measures {
		if m.ReviewBy != nil {
			dueMeasureIDs = append(dueMeasureIDs, m.ID)
		}
		for _, r := range m.Requests {
			switch r.Kind {
			case sanction.RequestKindAppeal:
				appealIDs = append(appealIDs, r.ID)
			case sanction.RequestKindRemediation:
				liftIDs = append(liftIDs, r.ID)
			}
		}
	}
	review := map[ids.MeasureID]*seller.Deadline{}
	if len(dueMeasureIDs) > 0 {
		rows, err := q.ReviewMeasureReviewByIDs(ctx, store.ReviewMeasureReviewByIDsParams{At: now, Ids: ids.UUIDs(dueMeasureIDs)})
		if err != nil {
			return err
		}
		for _, r := range rows {
			review[ids.From[ids.MeasureID](r.MeasureID)] = &seller.Deadline{Start: r.StartAt, Due: r.DueAt}
		}
	}
	request := map[ids.MeasureRequestID]*seller.Deadline{}
	if len(appealIDs) > 0 {
		rows, err := q.ReviewMeasureAppealByIDs(ctx, store.ReviewMeasureAppealByIDsParams{At: now, Ids: ids.UUIDs(appealIDs)})
		if err != nil {
			return err
		}
		for _, r := range rows {
			request[ids.From[ids.MeasureRequestID](r.RequestID)] = &seller.Deadline{Start: r.StartAt, Due: r.DueAt}
		}
	}
	if len(liftIDs) > 0 {
		rows, err := q.ReviewMeasureLiftRequestByIDs(ctx, store.ReviewMeasureLiftRequestByIDsParams{At: now, Ids: ids.UUIDs(liftIDs)})
		if err != nil {
			return err
		}
		for _, r := range rows {
			request[ids.From[ids.MeasureRequestID](r.RequestID)] = &seller.Deadline{Start: r.StartAt, Due: r.DueAt}
		}
	}
	for i := range measures {
		measures[i].ReviewDeadline = review[measures[i].ID]
		for j := range measures[i].Requests {
			measures[i].Requests[j].DecideDeadline = request[measures[i].Requests[j].ID]
		}
	}
	return nil
}

func (s *Service) audit(ctx context.Context, adminID ids.AdminID, action string, measureID ids.MeasureID, detail map[string]any) error {
	return s.d.Audit.Record(ctx, adminaudit.Entry{
		Actor: adminaudit.Actor{AdminID: adminID, Action: action}, TargetType: "measure", TargetID: measureID.String(), Detail: detail,
	})
}

func deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}
