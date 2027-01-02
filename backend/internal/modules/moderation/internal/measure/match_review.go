package measure

import (
	"context"
	"errors"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/ledger"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func (s *Service) AssessRepostInTx(ctx context.Context, in sanction.AssessRepostInput) (sanction.AssessRepostResult, error) {
	q := store.New(s.d.DB.Conn(ctx))
	parties, found, err := s.lockRepostSources(ctx, q, in)
	if err != nil || !found {
		return sanction.AssessRepostResult{Action: sanction.AssessActionNone}, err
	}
	if err := s.checkTarget(ctx, q, sanction.CreateMeasureInput{StoreID: in.StoreID}, parties.owner); err != nil {
		return sanction.AssessRepostResult{}, err
	}
	return s.disposeRepost(ctx, q, parties, in, ids.New[ids.MeasureID](uuid.NewV7))
}

func (s *Service) replaceRepost(ctx context.Context, in sanction.AssessRepostInput, measureID ids.MeasureID) (sanction.AssessRepostResult, error) {
	q := store.New(s.d.DB.Conn(ctx))
	parties, found, err := s.lockRepostSources(ctx, q, in)
	if err != nil || !found {
		return sanction.AssessRepostResult{Action: sanction.AssessActionNone}, err
	}
	return s.disposeRepost(ctx, q, parties, in, measureID)
}

type repostParties struct {
	owner       seller.StoreStanding
	root, entry store.ModerationMeasure
}

func (s *Service) lockRepostSources(ctx context.Context, q *store.Queries, in sanction.AssessRepostInput) (repostParties, bool, error) {
	var none repostParties
	if _, ok := db.TxFrom(ctx); !ok {
		return none, false, errors.New("seller: AssessRepostInTx requires the caller's transaction")
	}
	if s.d.Calendar == nil {
		return none, false, errors.New("seller: AssessRepostInTx requires Calendar")
	}
	if s.d.ContentMatch == nil {
		return none, false, errors.New("seller: AssessRepostInTx requires ContentMatch")
	}
	if err := validateAssessRepost(in); err != nil {
		return none, false, err
	}
	if contentmatch.Classify(in.PDQDistance, in.TitleJaccard) == contentmatch.MatchConfidenceNone {
		return none, false, apperr.DeveloperOnly(apperr.KindInvalidInput, "match confidence does not qualify for review")
	}
	owner, err := s.d.Stores.StoreStanding(ctx, in.StoreID)
	if err != nil {
		return none, false, err
	}
	root, err := q.MeasureByID(ctx, in.Candidate.RootMeasureID)
	if errors.Is(err, pgx.ErrNoRows) {
		return none, false, nil
	}
	if err != nil {
		return none, false, err
	}
	entry, err := q.MeasureByID(ctx, in.Candidate.MeasureID)
	if errors.Is(err, pgx.ErrNoRows) {
		return none, false, nil
	}
	if err != nil {
		return none, false, err
	}
	if !repostSourceEnforced(root, entry) {
		return none, false, nil
	}
	if err := s.d.Stores.LockAccountStores(ctx, repostAccounts(owner, root, entry)); err != nil {
		return none, false, err
	}
	idList := []ids.MeasureID{root.ID, entry.ID}
	slices.SortFunc(idList, ids.MeasureID.Compare)
	idList = slices.Compact(idList)
	locked, err := q.MeasuresByIDs(ctx, ids.UUIDs(idList))
	if err != nil {
		return none, false, err
	}
	if !sameMeasureIDs(idList, measureIDs(locked)) {
		return none, false, nil
	}
	byID := make(map[ids.MeasureID]store.ModerationMeasure, len(locked))
	for _, row := range locked {
		byID[row.ID] = row
	}
	root, entry = byID[in.Candidate.RootMeasureID], byID[in.Candidate.MeasureID]
	if !repostSourceEnforced(root, entry) {
		return none, false, nil
	}
	sampled, err := s.d.ContentMatch.SampleActive(ctx, in.Candidate.ID)
	if err != nil {
		return none, false, err
	}
	if !sampled {
		return none, false, nil
	}
	owner, err = s.d.Stores.StoreStanding(ctx, in.StoreID)
	if err != nil {
		return none, false, err
	}
	return repostParties{owner: owner, root: root, entry: entry}, true, nil
}

func (s *Service) disposeRepost(ctx context.Context, q *store.Queries, parties repostParties, in sanction.AssessRepostInput, replacementID ids.MeasureID) (sanction.AssessRepostResult, error) {
	owner, root := parties.owner, parties.root
	activeMeasureID, err := q.ActiveTakedownOfContent(ctx, store.ActiveTakedownOfContentParams{
		ContentKind: string(in.Content.Kind), ContentID: in.Content.ID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		activeMeasureID = ids.MeasureID{}
	} else if err != nil {
		return sanction.AssessRepostResult{}, err
	}
	open, err := q.OpenMatchReviewOfContent(ctx, store.OpenMatchReviewOfContentParams{
		ContentKind: string(in.Content.Kind), ContentID: in.Content.ID,
	})
	hasOpen := !errors.Is(err, pgx.ErrNoRows)
	if err != nil && hasOpen {
		return sanction.AssessRepostResult{}, err
	}
	confidence := contentmatch.Classify(in.PDQDistance, in.TitleJaccard)
	takeDown := confidence == contentmatch.MatchConfidenceHigh && !in.ReviewOnly
	if !activeMeasureID.IsZero() || hasOpen && (!takeDown || open.MeasureID != nil) {
		return sanction.AssessRepostResult{Action: sanction.AssessActionNone}, nil
	}
	cal, err := s.d.Calendar.Load(ctx)
	if err != nil {
		return sanction.AssessRepostResult{}, err
	}
	now := s.now()
	dueAt, ok := cal.AddBusinessDays(now, 2)
	if !ok {
		return sanction.AssessRepostResult{}, sanction.ErrCalendarCoverage
	}
	event, err := s.d.ContentMatch.RecordMatchEvent(ctx, contentmatch.MatchEventInput{
		ContentKind: in.Content.Kind, ContentID: in.Content.ID, Identity: in.Identity, OwnerAccountID: owner.AccountID,
		Entry: in.Candidate, PDQDistance: in.PDQDistance, TitleJaccard: in.TitleJaccard, ContentAssetID: in.ContentAssetID, CreatedAt: now,
	})
	if err != nil {
		return sanction.AssessRepostResult{}, err
	}
	var measureID *ids.MeasureID
	reviewID := ids.New[ids.MatchReviewID](uuid.NewV7)
	evidenceRef := in.EvidenceRef
	if takeDown {
		created, err := s.insertContentMatch(ctx, sanction.CreateContentMatchMeasureInput{
			MatchEventID: event.ID, StoreID: owner.StoreID, Statement: text.MeasureContentMatchAutoStatement().String(),
			DerivedFromMeasureID: root.ID, Takedown: sanction.ContentTakedown{Contents: []sanction.TakedownContent{{ContentRef: in.Content, EvidenceRef: in.EvidenceRef}}},
		}, replacementID)
		if err != nil {
			return sanction.AssessRepostResult{}, err
		}
		measure := created.Measure
		measureID = &measure.ID
		if len(measure.Contents) > 0 && measure.Contents[0].EvidenceRef != nil {
			v := *measure.Contents[0].EvidenceRef
			evidenceRef = &v
		}
	}
	if hasOpen {
		cause := string(sanction.MeasureSystemCauseContentMatch)
		if _, err := q.CloseMatchReview(ctx, store.CloseMatchReviewParams{ID: open.ID.UUID(), Status: string(sanction.MatchReviewVoided), SystemCause: &cause, Now: &now}); err != nil {
			return sanction.AssessRepostResult{}, err
		}
	}
	openedSnapshots := make(map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef)
	if evidenceRef != nil {
		openedSnapshots[in.Content] = *evidenceRef
	}
	if err := s.d.Content.OpenMatchReview(ctx, contentaction.ReviewOpening{ReviewID: reviewID, StoreID: owner.StoreID, Content: in.Content, EvidenceSnapshots: openedSnapshots}); err != nil {
		return sanction.AssessRepostResult{}, err
	}
	if ref, ok := openedSnapshots[in.Content]; ok && !takeDown {
		v := ref
		evidenceRef = &v
	}
	var evidenceOwnerKind *string
	var evidenceSnapshotID *uuid.UUID
	if evidenceRef != nil {
		ownerKind := string(evidenceRef.OwnerKind)
		evidenceOwnerKind = &ownerKind
		evidenceSnapshotID = &evidenceRef.SnapshotID
	}
	review, err := q.InsertMatchReview(ctx, store.InsertMatchReviewParams{
		ID: reviewID, MatchEventID: event.ID, StoreID: owner.StoreID, AccountID: owner.AccountID, SourceMeasureID: root.ID,
		ContentKind: string(in.Content.Kind), ContentID: in.Content.ID, MeasureID: measureID, Status: string(sanction.MatchReviewOpen),
		EvidenceOwnerKind: evidenceOwnerKind, EvidenceSnapshotID: evidenceSnapshotID,
		OpenedAt: now, DueAt: dueAt, CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		return sanction.AssessRepostResult{}, err
	}
	reviewModel := toMatchReview(review, &owner.Name)
	reviewModel.EntryMeasureID = event.EntryMeasureID
	reviewModel.EntryContentKind = event.EntryContentKind
	reviewModel.EntryContentID = event.EntryContentID
	reviewModel.PDQDistance = event.PDQDistance
	reviewModel.TitleJaccard = event.TitleJaccard
	out := sanction.AssessRepostResult{Review: &reviewModel}
	if measureID == nil {
		out.Action = sanction.AssessActionPendingReview
		return out, nil
	}
	measureRow, err := q.MeasureByID(ctx, *measureID)
	if err != nil {
		return sanction.AssessRepostResult{}, err
	}
	created, err := s.readRow(ctx, q, measureRow, detailAdmin, now)
	if err != nil {
		return sanction.AssessRepostResult{}, err
	}
	out.Action = sanction.AssessActionAutoTakedown
	out.Measure = &created
	if hasOpen {
		if err := s.releaseReviewHold(ctx, open); err != nil {
			return sanction.AssessRepostResult{}, err
		}
	}
	return out, nil
}

func (s *Service) releaseReviewHold(ctx context.Context, review store.ModerationMatchReview) error {
	hold, ok, err := reviewHold(review)
	if err != nil || !ok {
		return err
	}
	return s.pres.Release(ctx, hold.owner, hold.holder)
}

func repostAccounts(owner seller.StoreStanding, root, entry store.ModerationMeasure) []ids.AccountID {
	accounts := []ids.AccountID{owner.AccountID, root.AccountID, entry.AccountID}
	slices.SortFunc(accounts, ids.AccountID.Compare)
	return slices.Compact(accounts)
}

func repostSourceEnforced(root, entry store.ModerationMeasure) bool {
	return root.Status == string(sanction.MeasureStatusEnforced) && root.Kind == string(sanction.MeasureContentTakedown) && entry.Status == string(sanction.MeasureStatusEnforced)
}

func (s *Service) LockRepostParties(ctx context.Context, storeID ids.StoreID, candidate contentmatch.Candidate) (bool, error) {
	if _, ok := db.TxFrom(ctx); !ok {
		return false, errors.New("seller: LockRepostParties requires the caller's transaction")
	}
	q := store.New(s.d.DB.Conn(ctx))
	owner, err := s.d.Stores.StoreStanding(ctx, storeID)
	if err != nil {
		return false, err
	}
	root, entry, found, err := repostSource(ctx, q, candidate)
	if err != nil || !found {
		return false, err
	}
	if err := s.d.Stores.LockAccountStores(ctx, repostAccounts(owner, root, entry)); err != nil {
		return false, err
	}
	root, entry, found, err = repostSource(ctx, q, candidate)
	if err != nil || !found || !repostSourceEnforced(root, entry) {
		return false, err
	}
	return s.d.ContentMatch.SampleActive(ctx, candidate.ID)
}

func repostSource(ctx context.Context, q *store.Queries, candidate contentmatch.Candidate) (root, entry store.ModerationMeasure, found bool, err error) {
	root, err = q.MeasureByID(ctx, candidate.RootMeasureID)
	if errors.Is(err, pgx.ErrNoRows) {
		return root, entry, false, nil
	}
	if err != nil {
		return root, entry, false, err
	}
	entry, err = q.MeasureByID(ctx, candidate.MeasureID)
	if errors.Is(err, pgx.ErrNoRows) {
		return root, entry, false, nil
	}
	if err != nil {
		return root, entry, false, err
	}
	return root, entry, true, nil
}

func validateAssessRepost(in sanction.AssessRepostInput) error {
	if err := sanction.Positive(in.StoreID); err != nil {
		return err
	}
	if in.Identity == "" {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "content identity is required").On("Identity")
	}
	if (in.Content.Kind != contentkind.Product && in.Content.Kind != contentkind.Post) || in.Content.ID == uuid.Nil() {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "content kind or id is invalid").On("Content")
	}
	if in.Candidate.ID.IsZero() || in.Candidate.MeasureID.IsZero() || in.Candidate.RootMeasureID.IsZero() || in.Candidate.ContentID == uuid.Nil() || in.Candidate.OwnerAccountID.IsZero() || !in.Candidate.ContentKind.Valid() || in.Candidate.Quality < 50 || in.Candidate.Quality > 100 {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "match candidate is invalid").On("Candidate")
	}
	return sanction.ValidateContentTargets("Content", []sanction.TakedownContent{{ContentRef: in.Content, EvidenceRef: in.EvidenceRef}})
}

func (s *Service) GetMatchReview(ctx context.Context, reviewID ids.MatchReviewID) (sanction.MatchReview, error) {
	if s.d.ContentMatch == nil {
		return sanction.MatchReview{}, errors.New("seller: GetMatchReview requires ContentMatch")
	}
	var out sanction.MatchReview
	read := func(ctx context.Context) error {
		var err error
		out, err = s.getMatchReview(ctx, store.New(s.d.DB.Conn(ctx)), reviewID)
		return err
	}
	if _, ok := db.TxFrom(ctx); ok {
		err := read(ctx)
		return out, err
	}
	err := s.d.DB.InReadSnapshot(ctx, read)
	if err != nil {
		return sanction.MatchReview{}, err
	}
	return out, err
}

func (s *Service) getMatchReview(ctx context.Context, q *store.Queries, reviewID ids.MatchReviewID) (sanction.MatchReview, error) {
	row, err := q.MatchReviewByID(ctx, reviewID.UUID())
	if errors.Is(err, pgx.ErrNoRows) {
		return sanction.MatchReview{}, apperr.ForUser(apperr.KindNotFound, text.MeasureReviewItemNotFound())
	}
	if err != nil {
		return sanction.MatchReview{}, err
	}
	event, err := s.d.ContentMatch.MatchEventByID(ctx, row.MatchEventID)
	if err != nil {
		return sanction.MatchReview{}, err
	}
	stores, err := s.d.Stores.StoreStandings(ctx, []ids.StoreID{row.StoreID})
	if err != nil {
		return sanction.MatchReview{}, err
	}
	name := stores[row.StoreID].Name
	result := toMatchReview(row, &name)
	result.EntryMeasureID = event.EntryMeasureID
	result.EntryContentKind = event.EntryContentKind
	result.EntryContentID = event.EntryContentID
	result.PDQDistance = event.PDQDistance
	result.TitleJaccard = event.TitleJaccard
	result.CanResolve = result.Status == sanction.MatchReviewOpen
	entryContents, err := q.MeasureContents(ctx, []uuid.UUID{event.EntryMeasureID.UUID()})
	if err != nil {
		return sanction.MatchReview{}, err
	}
	for _, content := range entryContents {
		if contentkind.Kind(content.ContentKind) == event.EntryContentKind && content.ContentID == event.EntryContentID {
			result.EntryEvidenceRef = sanction.EvidenceRefOf(content.EvidenceOwnerKind, content.EvidenceSnapshotID)
		}
	}
	if row.MeasureID != nil {
		requests, err := q.RequestsByMeasures(ctx, []uuid.UUID{(*row.MeasureID).UUID()})
		if err != nil {
			return sanction.MatchReview{}, err
		}
		for _, request := range requests {
			if request.Kind == string(sanction.RequestKindAppeal) && request.State == string(sanction.RequestPending) {
				result.CanResolve = false
				break
			}
		}
	}
	return result, nil
}

func toMatchReview(row store.ModerationMatchReview, storeName *string) sanction.MatchReview {
	name := ""
	if storeName != nil {
		name = *storeName
	}
	out := sanction.MatchReview{
		ID: row.ID, MatchEventID: row.MatchEventID, Version: row.Version, Status: sanction.MatchReviewStatus(row.Status), StoreID: row.StoreID,
		StoreName: name, AccountID: row.AccountID, SourceMeasureID: row.SourceMeasureID, ContentKind: contentkind.Kind(row.ContentKind),
		ContentID: row.ContentID, MeasureID: row.MeasureID, OpenedAt: row.OpenedAt, DueAt: row.DueAt, CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt, ClosedAt: row.ClosedAt,
	}
	out.EvidenceRef = sanction.EvidenceRefOf(row.EvidenceOwnerKind, row.EvidenceSnapshotID)
	if row.ClosedByAdminID != nil {
		out.ClosedBy.AdminID = row.ClosedByAdminID
	}
	if row.ClosedBySystemCause != nil {
		cause := sanction.MeasureSystemCause(*row.ClosedBySystemCause)
		out.ClosedBy.SystemCause = &cause
	}
	return out
}

func (s *Service) ResolveMatchReview(ctx context.Context, in sanction.ResolveMatchReviewInput) (sanction.ResolveMatchReviewResult, error) {
	if s.d.ContentMatch == nil {
		return sanction.ResolveMatchReviewResult{}, errors.New("seller: ResolveMatchReview requires ContentMatch")
	}
	if in.Actor.AdminID.IsZero() || in.Actor.Action == "" {
		return sanction.ResolveMatchReviewResult{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "admin and action are required").On("Actor")
	}
	if in.ExpectedVersion <= 0 {
		return sanction.ResolveMatchReviewResult{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "expected version must be positive").On("ExpectedVersion")
	}
	if err := sanction.OneOf(in.Decision, sanction.MatchReviewDecisionValues(), "Decision", apperr.DeveloperOnly(apperr.KindInvalidInput, "match review decision is invalid")); err != nil {
		return sanction.ResolveMatchReviewResult{}, err
	}
	statement, err := sanction.Optional(in.Statement, 2000, "Statement", func(n int) uitext.Message {
		return text.MeasureStatementTooLong(text.MeasureStatementTooLongArgs{Max: n})
	})
	if err != nil {
		return sanction.ResolveMatchReviewResult{}, err
	}
	note, err := sanction.Optional(in.Note, 2000, "Note", func(n int) uitext.Message {
		return text.MeasureInternalNoteTooLong(text.MeasureInternalNoteTooLongArgs{Max: n})
	})
	if err != nil {
		return sanction.ResolveMatchReviewResult{}, err
	}
	if in.Decision == sanction.MatchReviewRelease {
		if in.Images != nil || in.SeenSnapshotID != nil {
			return sanction.ResolveMatchReviewResult{}, apperr.ForUser(apperr.KindInvalidInput, text.MeasureTakedownImageChoiceNotAllowed()).On("Images")
		}
		if in.Category != "" || in.Severity != "" || statement != nil {
			return sanction.ResolveMatchReviewResult{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "finding fields cannot be set when releasing a review item")
		}
	} else if err := s.refuseCorrection(in.Correction); err != nil {
		return sanction.ResolveMatchReviewResult{}, err
	}
	var result sanction.ResolveMatchReviewResult
	err = s.retryScope(ctx, func() error {
		var lift *liftPlan
		if in.Decision == sanction.MatchReviewRelease {
			var err error
			if lift, err = s.prepareReviewLift(ctx, in.Actor.AdminID, in.Correction, in.ReviewID); err != nil {
				return err
			}
		}
		return s.d.DB.InTx(ctx, func(ctx context.Context) error {
			q := store.New(s.d.DB.Conn(ctx))
			row, err := q.MatchReviewByID(ctx, in.ReviewID.UUID())
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.ForUser(apperr.KindNotFound, text.MeasureReviewItemNotFound())
			}
			if err != nil {
				return err
			}
			source, err := q.MeasureByID(ctx, row.SourceMeasureID)
			if err != nil {
				return measureReadError(ctx, err)
			}
			var target store.ModerationMeasure
			if row.MeasureID != nil {
				target, err = q.MeasureByID(ctx, *row.MeasureID)
				if err != nil {
					return measureReadError(ctx, err)
				}
			}
			var scope revokeScope
			var lockedAccounts []ids.AccountID
			also := lift.also()
			if in.Decision == sanction.MatchReviewRelease && row.MeasureID != nil {
				also.accounts = append(also.accounts, row.AccountID)
				also.measures = append(also.measures, source)
				scope, target, err = s.lockForRevoke(ctx, q, target.ID, true, also)
				if err != nil {
					return err
				}
				lockedAccounts = scope.lockedAccounts
			} else {
				measures := []store.ModerationMeasure{source}
				if row.MeasureID != nil {
					measures = append(measures, target)
				}
				measures = append(measures, also.measures...)
				accounts := append([]ids.AccountID{row.AccountID}, also.accounts...)
				identity := false
				for _, m := range measures {
					accounts = append(accounts, m.AccountID)
					identity = identity || m.Kind == string(sanction.MeasureTermination)
				}
				lockedAccounts = sortedUniqueAccounts(accounts)
				byID, err := s.lockMeasureScope(ctx, q, lockedAccounts, identity, sortedUniqueIDs(measureIDs(measures)))
				if err != nil {
					return err
				}
				source = byID[source.ID]
				if row.MeasureID != nil {
					target = byID[target.ID]
				}
			}
			lockedReview, err := q.MatchReviewByID(ctx, in.ReviewID.UUID())
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.ForUser(apperr.KindNotFound, text.MeasureReviewItemNotFound())
			}
			if err != nil {
				return err
			}
			if lockedReview.Version != in.ExpectedVersion {
				return apperr.DeveloperOnly(apperr.KindVersionConflict, "review item was modified")
			}
			if lockedReview.Status != string(sanction.MatchReviewOpen) {
				return apperr.ForUser(apperr.KindFailedPrecondition, text.MeasureReviewItemClosed())
			}
			evidenceOwner := lockedReview.EvidenceOwnerKind
			if lockedReview.MeasureID != nil {
				requests, err := q.RequestsByMeasures(ctx, []uuid.UUID{(*lockedReview.MeasureID).UUID()})
				if err != nil {
					return err
				}
				for _, request := range requests {
					if request.Kind == string(sanction.RequestKindAppeal) && request.State == string(sanction.RequestPending) {
						return apperr.ForUser(apperr.KindFailedPrecondition, text.ActionUnavailableAppealPending())
					}
				}
			}
			adminID := in.Actor.AdminID
			now := s.now()
			var resolvedMeasure *sanction.Measure
			if in.Decision == sanction.MatchReviewRelease {
				open := lockedReview
				if err := s.applyLift(ctx, q, lift, lockedAccounts); err != nil {
					return err
				}
				closeReview := func(ctx context.Context) error {
					if open.MeasureID != nil && note != nil {
						if _, err := q.InsertGovernanceNote(ctx, store.InsertGovernanceNoteParams{NoteID: uuid.NewV7(), MeasureID: open.MeasureID, AdminID: adminID, Body: *note, Now: now}); err != nil {
							return err
						}
					}
					updated, err := q.CloseMatchReview(ctx, store.CloseMatchReviewParams{ID: open.ID.UUID(), Status: string(sanction.MatchReviewReleased), AdminID: ids.UUIDPtr(&adminID), Now: &now})
					if err != nil {
						return err
					}
					lockedReview = updated
					return nil
				}
				if open.MeasureID != nil {
					plan, err := s.planRevoke(ctx, q, scope, target, now)
					if err != nil {
						return err
					}
					plan.replacement = lift.replacing()
					revoked, err := s.revoke(ctx, q, plan, target, sanction.MeasureActor{AdminID: &adminID}, sanction.RevokeAdminCorrection, now, &open, ownRows{review: closeReview})
					if err != nil {
						return err
					}
					measure, err := s.readRow(ctx, q, revoked, detailAdmin, now)
					if err != nil {
						return err
					}
					resolvedMeasure = &measure
				} else {
					if err := s.d.Content.CloseMatchReview(ctx, closedNotice(open, sanction.MatchReviewReleased)); err != nil {
						return err
					}
					if err := s.freezeReplacement(ctx, lift.replacing()); err != nil {
						return err
					}
					if err := closeReview(ctx); err != nil {
						return err
					}
					if err := s.placeReplacement(ctx, lift.replacing()); err != nil {
						return err
					}
				}
				if err := s.recordCorrection(ctx, q, lift, now); err != nil {
					return err
				}
			} else {
				if frozen := lockedReview.EvidenceSnapshotID; frozen != nil && (in.SeenSnapshotID == nil || *in.SeenSnapshotID != *frozen) {
					return apperr.ForUser(apperr.KindVersionConflict, text.MeasureTakedownContentChanged()).On("SeenSnapshotID")
				}
				closeContent := func(ctx context.Context) error {
					return s.d.Content.CloseMatchReview(ctx, contentaction.ReviewClosing{
						ReviewID: lockedReview.ID, StoreID: lockedReview.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Kind(lockedReview.ContentKind), ID: lockedReview.ContentID},
						EvidenceRef: sanction.EvidenceRefOf(lockedReview.EvidenceOwnerKind, lockedReview.EvidenceSnapshotID),
					})
				}
				measure, err := s.confirmMatchReview(ctx, q, lockedReview, source, in, statement, note, adminID, now, closeContent)
				if err != nil {
					return err
				}
				resolvedMeasure = measure
				var measureID *ids.MeasureID
				if measure != nil {
					measureID = &measure.ID
				}
				updated, err := q.CloseMatchReview(ctx, store.CloseMatchReviewParams{ID: lockedReview.ID.UUID(), MeasureID: ids.UUIDPtr(measureID), Status: string(sanction.MatchReviewConfirmed), AdminID: ids.UUIDPtr(&adminID), Now: &now})
				if err != nil {
					return err
				}
				lockedReview = updated
			}
			detail := map[string]any{"decision": string(in.Decision)}
			if note != nil {
				detail["note"] = *note
			}
			if err := s.d.Audit.Record(ctx, adminaudit.Entry{Actor: in.Actor, TargetType: "match_review", TargetID: lockedReview.ID.String(), Detail: detail}); err != nil {
				return err
			}
			if evidenceOwner != nil {
				owner, ok := preservationOwner(contentkind.EvidenceOwnerKind(*evidenceOwner))
				if !ok {
					return errors.New("seller/measure: unknown match review evidence owner")
				}
				if err := s.pres.Release(ctx, owner, preservation.Holder{Kind: preservation.HolderMatchReview, ID: lockedReview.ID.UUID()}); err != nil {
					return err
				}
			}
			resolved, err := s.getMatchReview(ctx, q, lockedReview.ID)
			if err != nil {
				return err
			}
			result = sanction.ResolveMatchReviewResult{Review: resolved, Measure: resolvedMeasure}
			return nil
		})
	})
	return result, err
}

func (s *Service) confirmMatchReview(ctx context.Context, q *store.Queries, review store.ModerationMatchReview, source store.ModerationMeasure, in sanction.ResolveMatchReviewInput, statement, note *string, adminID ids.AdminID, now time.Time, closeContent func(context.Context) error) (*sanction.Measure, error) {
	if source.LeadFindingID == nil {
		return nil, apperr.ForUser(apperr.KindFailedPrecondition, text.MeasureTakedownNoPrimaryFinding())
	}
	lead, err := q.ViolationByID(ctx, *source.LeadFindingID)
	if err != nil {
		return nil, err
	}
	rootCategory := policy.Category(lead.Category)
	rootSeverity := sanction.Severity(lead.Severity)
	if lead.EscalatedFrom != nil {
		rootSeverity = sanction.Severity(*lead.EscalatedFrom)
	}
	contentKind := contentkind.Kind(review.ContentKind)
	if review.MeasureID == nil {
		category, severity, err := s.selectMatchCategoryAndSeverity(contentKind, rootCategory, rootSeverity, in)
		if err != nil {
			return nil, err
		}
		statementText := ""
		if statement != nil {
			statementText = *statement
		}
		if statementText == "" {
			statementText = text.MeasureContentMatchConfirmStatement().String()
		}
		derivation := sanction.MeasureDerivationContentMatch
		automatedDecision := sanction.AutomatedDecisionNot
		lockedStore, err := s.d.Stores.StoreStanding(ctx, review.StoreID)
		if err != nil {
			return nil, err
		}
		var evidenceRef *contentkind.EvidenceSnapshotRef
		if review.EvidenceOwnerKind != nil && review.EvidenceSnapshotID != nil {
			evidenceRef = &contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerKind(*review.EvidenceOwnerKind), SnapshotID: *review.EvidenceSnapshotID}
		}
		created, err := s.create(ctx, q, sanction.CreateMeasureInput{
			AdminID: adminID, StoreID: review.StoreID, Kind: sanction.MeasureContentTakedown, Statement: statementText,
			Violation:            &sanction.ViolationBasis{Finding: &sanction.NewFinding{Category: category, Severity: severity}},
			Takedown:             &sanction.ContentTakedown{Contents: []sanction.TakedownContent{{ContentRef: contentkind.ContentRef{Kind: contentKind, ID: review.ContentID}, EvidenceRef: evidenceRef, Images: in.Images}}},
			DerivedFromMeasureID: &review.SourceMeasureID, Derivation: &derivation, AutomatedDetection: true,
			AutomatedDecision: &automatedDecision,
		}, nil, sanction.MeasureActor{AdminID: &adminID}, false, &lockedStore, nil)
		if err != nil {
			return nil, err
		}
		if note != nil {
			if _, err := q.InsertGovernanceNote(ctx, store.InsertGovernanceNoteParams{NoteID: uuid.NewV7(), MeasureID: &created.Measure.ID, AdminID: adminID, Body: *note, Now: now}); err != nil {
				return nil, err
			}
		}
		if err := closeContent(ctx); err != nil {
			return nil, err
		}
		measure := created.Measure
		return &measure, nil
	}

	owned, err := q.OriginFindings(ctx, (*review.MeasureID).UUID())
	if err != nil {
		return nil, err
	}
	target, err := q.MeasureByID(ctx, *review.MeasureID)
	if err != nil {
		return nil, err
	}
	if target.Status != string(sanction.MeasureStatusEnforced) {
		return nil, apperr.ForUser(apperr.KindFailedPrecondition, text.MeasureTakedownNotActive())
	}
	current, err := s.readRow(ctx, q, target, detailAdmin, now)
	if err != nil {
		return nil, err
	}
	if len(owned) == 0 {
		category, severity, escalatedFrom, err := s.resolveMatchCategoryAndSeverityWithEscalationApplied(ctx, q, review.AccountID, contentKind, rootCategory, rootSeverity, in, now)
		if err != nil {
			return nil, err
		}
		nextStatement := target.Statement
		if statement != nil && *statement != target.Statement {
			if current.Appeal() != nil {
				return nil, apperr.ForUser(apperr.KindFailedPrecondition, text.ActionUnavailableRequestPendingFrozenUpdateStatement())
			}
			nextStatement = *statement
		}
		if err := s.sampleConfirmed(ctx, q, review, target, category, in.Images, now); err != nil {
			return nil, err
		}
		if _, err := s.d.ContentMatch.UpdateMeasureEndsAt(ctx, target.ID, target.CurrentRevision+1, target.EndsAt); err != nil {
			return nil, err
		}
		if err := closeContent(ctx); err != nil {
			return nil, err
		}
		finding, err := ledger.AddFinding(ctx, q, ledger.Finding{Violation: store.InsertViolationParams{
			ID: uuid.NewV7(), StoreID: target.StoreID, AccountID: target.AccountID, Category: string(category), Severity: string(severity),
			EscalatedFrom: (*string)(escalatedFrom), OriginMeasureID: target.ID.UUID(), AdminID: adminID, Now: now,
		}})
		if err != nil {
			return nil, err
		}
		if err := ledger.Cite(ctx, q, target.ID, finding.ID); err != nil {
			return nil, err
		}
		updated, err := q.ConfirmContentMatchMeasure(ctx, store.ConfirmContentMatchMeasureParams{
			LeadFindingID: &finding.ID, Statement: nextStatement, Now: now, AdminID: adminID.UUID(), ID: target.ID, ExpectedVersion: target.Version,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errMeasureVersion()
		}
		if err != nil {
			return nil, err
		}
		if err := events.Publish(ctx, s.d.Events, sanction.MeasureRevised{EventID: uuid.NewV7(), OccurredAt: now, MeasureID: target.ID, StoreID: *target.StoreID, AccountID: target.AccountID, Revision: updated.CurrentRevision, EndsAt: updated.EndsAt}); err != nil {
			return nil, err
		}
	} else {
		var fields []string
		if in.Category != "" {
			fields = append(fields, "Category")
		}
		if in.Severity != "" {
			fields = append(fields, "Severity")
		}
		if len(fields) > 0 {
			return nil, apperr.ForUser(apperr.KindInvalidInput, text.MeasureFindingAlreadyExists()).On(fields...)
		}
		changed := statement != nil && *statement != target.Statement
		if changed {
			if current.Appeal() != nil {
				return nil, apperr.ForUser(apperr.KindFailedPrecondition, text.ActionUnavailableRequestPendingFrozenUpdateStatement())
			}
			if _, err := s.d.ContentMatch.UpdateMeasureEndsAt(ctx, target.ID, target.CurrentRevision+1, target.EndsAt); err != nil {
				return nil, err
			}
		}
		if target.LeadFindingID == nil {
			return nil, apperr.ForUser(apperr.KindFailedPrecondition, text.MeasureTakedownNoPrimaryFinding())
		}
		primary, err := q.ViolationByID(ctx, *target.LeadFindingID)
		if err != nil {
			return nil, err
		}
		if err := s.sampleConfirmed(ctx, q, review, target, policy.Category(primary.Category), in.Images, now); err != nil {
			return nil, err
		}
		if err := closeContent(ctx); err != nil {
			return nil, err
		}
		if changed {
			updated, err := ledger.Revise(ctx, q, store.AdvanceMeasureRevisionParams{ID: target.ID, ExpectedVersion: target.Version, Statement: *statement, EndsAt: target.EndsAt, AdminID: ids.UUIDPtr(&adminID), Now: now})
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, errMeasureVersion()
			}
			if err != nil {
				return nil, err
			}
			if err := events.Publish(ctx, s.d.Events, sanction.MeasureRevised{EventID: uuid.NewV7(), OccurredAt: now, MeasureID: target.ID, StoreID: *target.StoreID, AccountID: target.AccountID, Revision: updated.CurrentRevision, EndsAt: updated.EndsAt}); err != nil {
				return nil, err
			}
		}
	}
	if note != nil {
		if _, err := q.InsertGovernanceNote(ctx, store.InsertGovernanceNoteParams{NoteID: uuid.NewV7(), MeasureID: review.MeasureID, AdminID: adminID, Body: *note, Now: now}); err != nil {
			return nil, err
		}
	}
	updated, err := q.MeasureByID(ctx, *review.MeasureID)
	if err != nil {
		return nil, err
	}
	result, err := s.readRow(ctx, q, updated, detailAdmin, now)
	return &result, err
}

func (s *Service) selectMatchCategoryAndSeverity(contentKind contentkind.Kind, rootCategory policy.Category, rootSeverity sanction.Severity, in sanction.ResolveMatchReviewInput) (policy.Category, sanction.Severity, error) {
	category := in.Category
	if category != "" {
		if !slices.Contains(policy.Assessable(), category) || !category.AppliesTo(contentKind) {
			return "", "", apperr.ForUser(apperr.KindInvalidInput, text.MeasureCategoryNotForContent()).On("Category")
		}
	} else {
		category = rootCategory
		if !category.AppliesTo(contentKind) {
			return "", "", apperr.ForUser(apperr.KindInvalidInput, text.MeasureFindingCategoryNotApplicable()).On("Category")
		}
	}
	severity := in.Severity
	if severity == "" {
		severity = rootSeverity
	} else if !slices.Contains(sanction.SeverityValues(), severity) {
		return "", "", apperr.ForUser(apperr.KindInvalidInput, text.MeasureSeverityInvalid()).On("Severity")
	}
	return category, severity, nil
}

func (s *Service) resolveMatchCategoryAndSeverityWithEscalationApplied(ctx context.Context, q *store.Queries, accountID ids.AccountID, contentKind contentkind.Kind, rootCategory policy.Category, rootSeverity sanction.Severity, in sanction.ResolveMatchReviewInput, now time.Time) (policy.Category, sanction.Severity, *sanction.Severity, error) {
	category, severity, err := s.selectMatchCategoryAndSeverity(contentKind, rootCategory, rootSeverity, in)
	if err != nil {
		return "", "", nil, err
	}
	severity, escalatedFrom, err := escalate(ctx, q, accountID, severity, now)
	return category, severity, escalatedFrom, err
}
