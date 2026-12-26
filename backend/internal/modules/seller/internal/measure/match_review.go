package measure

import (
	"context"
	"errors"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func (s *Service) AssessRepostInTx(ctx context.Context, in model.AssessRepostInput) (model.AssessRepostResult, error) {
	if _, ok := db.TxFrom(ctx); !ok {
		return model.AssessRepostResult{}, errors.New("seller: AssessRepostInTx requires the caller's transaction")
	}
	if s.d.Calendar == nil {
		return model.AssessRepostResult{}, errors.New("seller: AssessRepostInTx requires Calendar")
	}
	if s.d.ContentMatch == nil {
		return model.AssessRepostResult{}, errors.New("seller: AssessRepostInTx requires ContentMatch")
	}
	if err := validateAssessRepost(in); err != nil {
		return model.AssessRepostResult{}, err
	}
	if contentmatch.Classify(in.PDQDistance, in.TitleJaccard) == contentmatch.MatchConfidenceNone {
		return model.AssessRepostResult{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "match confidence does not qualify for review")
	}
	q := store.New(s.d.DB.Conn(ctx))
	owner, err := q.StoreByID(ctx, in.StoreID)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.AssessRepostResult{}, model.Error(ctx, err)
	}
	if err != nil {
		return model.AssessRepostResult{}, err
	}
	root, err := q.MeasureByID(ctx, in.Candidate.RootMeasureID)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.AssessRepostResult{Action: model.AssessActionNone}, nil
	}
	if err != nil {
		return model.AssessRepostResult{}, err
	}
	entry, err := q.MeasureByID(ctx, in.Candidate.MeasureID)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.AssessRepostResult{Action: model.AssessActionNone}, nil
	}
	if err != nil {
		return model.AssessRepostResult{}, err
	}
	if root.Status != string(model.MeasureStatusEnforced) || root.Kind != string(model.MeasureContentTakedown) || entry.Status != string(model.MeasureStatusEnforced) {
		return model.AssessRepostResult{Action: model.AssessActionNone}, nil
	}
	accounts := []int64{owner.AccountID, root.AccountID, entry.AccountID}
	slices.Sort(accounts)
	accounts = slices.Compact(accounts)
	if err := stint.LockAccounts(ctx, q, accounts); err != nil {
		return model.AssessRepostResult{}, err
	}
	ids := []uuid.UUID{root.ID, entry.ID}
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return a.Compare(b) })
	ids = slices.Compact(ids)
	locked, err := q.LockMeasuresForRevoke(ctx, ids)
	if err != nil {
		return model.AssessRepostResult{}, err
	}
	if !sameMeasureIDs(ids, measureIDs(locked)) {
		return model.AssessRepostResult{Action: model.AssessActionNone}, nil
	}
	byID := make(map[uuid.UUID]store.SellerMeasure, len(locked))
	for _, row := range locked {
		byID[row.ID] = row
	}
	root, entry = byID[in.Candidate.RootMeasureID], byID[in.Candidate.MeasureID]
	if root.Status != string(model.MeasureStatusEnforced) || root.Kind != string(model.MeasureContentTakedown) || entry.Status != string(model.MeasureStatusEnforced) {
		return model.AssessRepostResult{Action: model.AssessActionNone}, nil
	}
	owner, err = q.StoreByID(ctx, in.StoreID)
	if err != nil {
		return model.AssessRepostResult{}, err
	}
	createInput := model.CreateMeasureInput{StoreID: in.StoreID}
	if err := s.checkTarget(ctx, q, createInput, owner); err != nil {
		return model.AssessRepostResult{}, err
	}
	activeMeasureID, err := q.ActiveTakedownOfContent(ctx, store.ActiveTakedownOfContentParams{
		ContentKind: string(in.Content.Kind), ContentID: in.Content.ID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		activeMeasureID = uuid.Nil()
	} else if err != nil {
		return model.AssessRepostResult{}, err
	}
	hasOpen, err := q.HasOpenMatchReview(ctx, store.HasOpenMatchReviewParams{
		ContentKind: string(in.Content.Kind), ContentID: in.Content.ID,
	})
	if err != nil {
		return model.AssessRepostResult{}, err
	}
	if activeMeasureID != uuid.Nil() || hasOpen {
		return model.AssessRepostResult{Action: model.AssessActionNone}, nil
	}
	cal, err := s.d.Calendar.Load(ctx)
	if err != nil {
		return model.AssessRepostResult{}, err
	}
	now := s.now()
	dueAt, ok := cal.AddBusinessDays(now, 2)
	if !ok {
		return model.AssessRepostResult{}, model.ErrCalendarCoverage
	}
	event, err := s.d.ContentMatch.RecordMatchEvent(ctx, s.d.DB.Conn(ctx), contentmatch.MatchEventInput{
		ContentKind: in.Content.Kind, ContentID: in.Content.ID, OwnerAccountID: owner.AccountID,
		Entry: in.Candidate, PDQDistance: in.PDQDistance, TitleJaccard: in.TitleJaccard, CreatedAt: now,
	})
	if err != nil {
		return model.AssessRepostResult{}, err
	}
	confidence := contentmatch.Classify(in.PDQDistance, in.TitleJaccard)
	var measureID *uuid.UUID
	reviewID := uuid.NewV7()
	evidenceRef := in.EvidenceRef
	if confidence == contentmatch.MatchConfidenceHigh {
		created, err := s.createContentMatchInTx(ctx, model.CreateContentMatchMeasureInput{
			MatchEventID: event.ID, StoreID: owner.StoreID, StatementToSeller: text.MeasureContentMatchAutoStatement().String(),
			DerivedFromMeasureID: root.ID, Takedown: model.ContentTakedown{Contents: []model.TakedownContent{{ContentRef: in.Content, EvidenceRef: in.EvidenceRef}}},
		}, true)
		if err != nil {
			return model.AssessRepostResult{}, err
		}
		measure := created.Measure
		measureID = &measure.ID
		if len(measure.Contents) > 0 && measure.Contents[0].EvidenceRef != nil {
			v := *measure.Contents[0].EvidenceRef
			evidenceRef = &v
		}
	}
	openedSnapshots := make(map[model.ContentRef]model.EvidenceSnapshotRef)
	if evidenceRef != nil {
		openedSnapshots[in.Content] = *evidenceRef
	}
	if confidence == contentmatch.MatchConfidenceLow {
		if err := events.Publish(ctx, s.d.Events, model.MatchReviewOpened{
			EventID: uuid.NewV7(), OccurredAt: now, ReviewID: reviewID, StoreID: owner.StoreID, AccountID: owner.AccountID,
			Content: in.Content, MeasureID: nil, EvidenceSnapshots: openedSnapshots,
		}); err != nil {
			return model.AssessRepostResult{}, err
		}
		if ref, ok := openedSnapshots[in.Content]; ok {
			v := ref
			evidenceRef = &v
		}
	} else {
		if err := events.Publish(ctx, s.d.Events, model.MatchReviewOpened{
			EventID: uuid.NewV7(), OccurredAt: now, ReviewID: reviewID, StoreID: owner.StoreID, AccountID: owner.AccountID,
			Content: in.Content, MeasureID: measureID, EvidenceSnapshots: openedSnapshots,
		}); err != nil {
			return model.AssessRepostResult{}, err
		}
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
		ContentKind: string(in.Content.Kind), ContentID: in.Content.ID, MeasureID: measureID, Status: string(model.MatchReviewOpen),
		EvidenceOwnerKind: evidenceOwnerKind, EvidenceSnapshotID: evidenceSnapshotID,
		OpenedAt: now, DueAt: dueAt, CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		return model.AssessRepostResult{}, err
	}
	reviewModel := toMatchReview(review, owner.StoreName)
	reviewModel.EntryMeasureID = event.EntryMeasureID
	reviewModel.EntryContentKind = event.EntryContentKind
	reviewModel.EntryContentID = event.EntryContentID
	reviewModel.PDQDistance = event.PDQDistance
	reviewModel.TitleJaccard = event.TitleJaccard
	out := model.AssessRepostResult{Review: &reviewModel}
	if measureID == nil {
		out.Action = model.AssessActionPendingReview
		return out, nil
	}
	measureRow, err := q.MeasureByID(ctx, *measureID)
	if err != nil {
		return model.AssessRepostResult{}, err
	}
	created, err := s.readRow(ctx, q, measureRow, detailAdmin, now)
	if err != nil {
		return model.AssessRepostResult{}, err
	}
	out.Action = model.AssessActionAutoTakedown
	out.Measure = &created
	return out, nil
}

func validateAssessRepost(in model.AssessRepostInput) error {
	if err := model.Positive(in.StoreID); err != nil {
		return err
	}
	if (in.Content.Kind != contentkind.Product && in.Content.Kind != contentkind.Post) || in.Content.ID == uuid.Nil() {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "content kind or id is invalid").On("Content")
	}
	if in.Candidate.ID == uuid.Nil() || in.Candidate.MeasureID == uuid.Nil() || in.Candidate.RootMeasureID == uuid.Nil() || in.Candidate.ContentID == uuid.Nil() || in.Candidate.OwnerAccountID <= 0 || !in.Candidate.ContentKind.Valid() || in.Candidate.Quality < 50 || in.Candidate.Quality > 100 {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "match candidate is invalid").On("Candidate")
	}
	return model.ValidateContentTargets("Content", []model.TakedownContent{{ContentRef: in.Content, EvidenceRef: in.EvidenceRef}})
}

func (s *Service) GetMatchReview(ctx context.Context, reviewID uuid.UUID) (model.MatchReview, error) {
	if s.d.ContentMatch == nil {
		return model.MatchReview{}, errors.New("seller: GetMatchReview requires ContentMatch")
	}
	var out model.MatchReview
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
		return model.MatchReview{}, err
	}
	return out, err
}

func (s *Service) getMatchReview(ctx context.Context, q *store.Queries, reviewID uuid.UUID) (model.MatchReview, error) {
	row, err := q.MatchReviewByID(ctx, reviewID)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.MatchReview{}, apperr.ForUser(apperr.KindNotFound, text.MeasureReviewItemNotFound())
	}
	if err != nil {
		return model.MatchReview{}, err
	}
	event, err := s.d.ContentMatch.MatchEventByID(ctx, s.d.DB.Conn(ctx), row.MatchEventID)
	if err != nil {
		return model.MatchReview{}, err
	}
	name := ""
	if names, err := q.MeasureStoreNames(ctx, []int64{row.StoreID}); err != nil {
		return model.MatchReview{}, err
	} else if len(names) > 0 && names[0].StoreName != nil {
		name = *names[0].StoreName
	}
	result := toMatchReview(row, &name)
	result.EntryMeasureID = event.EntryMeasureID
	result.EntryContentKind = event.EntryContentKind
	result.EntryContentID = event.EntryContentID
	result.PDQDistance = event.PDQDistance
	result.TitleJaccard = event.TitleJaccard
	result.CanResolve = result.Status == model.MatchReviewOpen
	if row.MeasureID != nil {
		requests, err := q.RequestsByMeasures(ctx, []uuid.UUID{*row.MeasureID})
		if err != nil {
			return model.MatchReview{}, err
		}
		for _, request := range requests {
			if request.Kind == string(model.RequestKindAppeal) && request.State == string(model.RequestPending) {
				result.CanResolve = false
				break
			}
		}
	}
	return result, nil
}

func toMatchReview(row store.SellerMatchReview, storeName *string) model.MatchReview {
	name := ""
	if storeName != nil {
		name = *storeName
	}
	out := model.MatchReview{
		ID: row.ID, MatchEventID: row.MatchEventID, Version: row.Version, Status: model.MatchReviewStatus(row.Status), StoreID: row.StoreID,
		StoreName: name, AccountID: row.AccountID, SourceMeasureID: row.SourceMeasureID, ContentKind: contentkind.Kind(row.ContentKind),
		ContentID: row.ContentID, MeasureID: row.MeasureID, OpenedAt: row.OpenedAt, DueAt: row.DueAt, CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt, ClosedAt: row.ClosedAt,
	}
	out.EvidenceRef = model.EvidenceRefOf(row.EvidenceOwnerKind, row.EvidenceSnapshotID)
	if row.ClosedByAdminID != nil {
		out.ClosedBy.AdminID = row.ClosedByAdminID
	}
	if row.ClosedBySystemCause != nil {
		cause := model.MeasureSystemCause(*row.ClosedBySystemCause)
		out.ClosedBy.SystemCause = &cause
	}
	return out
}

func (s *Service) ResolveMatchReview(ctx context.Context, in model.ResolveMatchReviewInput) (model.ResolveMatchReviewResult, error) {
	if s.d.ContentMatch == nil {
		return model.ResolveMatchReviewResult{}, errors.New("seller: ResolveMatchReview requires ContentMatch")
	}
	if in.Actor.AdminID <= 0 || in.Actor.Action == "" {
		return model.ResolveMatchReviewResult{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "admin and action are required").On("Actor")
	}
	if in.ExpectedVersion <= 0 {
		return model.ResolveMatchReviewResult{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "expected version must be positive").On("ExpectedVersion")
	}
	if err := model.OneOf(in.Decision, model.MatchReviewDecisionValues(), "Decision", apperr.DeveloperOnly(apperr.KindInvalidInput, "match review decision is invalid")); err != nil {
		return model.ResolveMatchReviewResult{}, err
	}
	statement, err := model.Optional(in.Statement, 2000, "Statement", func(n int) uitext.Message {
		return text.MeasureStatementTooLong(text.MeasureStatementTooLongArgs{Max: n})
	})
	if err != nil {
		return model.ResolveMatchReviewResult{}, err
	}
	note, err := model.Optional(in.Note, 2000, "Note", func(n int) uitext.Message {
		return text.MeasureInternalNoteTooLong(text.MeasureInternalNoteTooLongArgs{Max: n})
	})
	if err != nil {
		return model.ResolveMatchReviewResult{}, err
	}
	if in.Decision == model.MatchReviewRelease {
		if in.Category != "" || in.Severity != "" || statement != nil {
			return model.ResolveMatchReviewResult{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "finding fields cannot be set when releasing a review item")
		}
	}
	var result model.ResolveMatchReviewResult
	err = s.retryScope(ctx, func() error {
		return s.d.DB.InTx(ctx, func(ctx context.Context) error {
			q := store.New(s.d.DB.Conn(ctx))
			row, err := q.MatchReviewByID(ctx, in.ReviewID)
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.ForUser(apperr.KindNotFound, text.MeasureReviewItemNotFound())
			}
			if err != nil {
				return err
			}
			source, err := q.MeasureByID(ctx, row.SourceMeasureID)
			if err != nil {
				return model.Error(ctx, err)
			}
			var target store.SellerMeasure
			var closure revokeClosure
			var initialReopen reopenTargets
			if row.MeasureID != nil {
				target, err = q.MeasureByID(ctx, *row.MeasureID)
				if err != nil {
					return model.Error(ctx, err)
				}
				if in.Decision == model.MatchReviewRelease {
					closure, err = s.cascadeClosure(ctx, q, target, true)
					if err != nil {
						return err
					}
					initialReopen, err = s.discoverReopenTargets(ctx, q, append([]store.SellerMeasure{target}, closure.measures...))
					if err != nil {
						return err
					}
				}
			}
			revokeAccounts := make([]int64, 0)
			if row.MeasureID != nil {
				revokeAccounts = append(revokeAccounts, target.AccountID)
			}
			for _, item := range closure.measures {
				revokeAccounts = append(revokeAccounts, item.AccountID)
			}
			revokeAccounts = sortedUniqueAccounts(revokeAccounts)
			lockedAccounts := []int64{row.AccountID, source.AccountID}
			lockedAccounts = append(lockedAccounts, revokeAccounts...)
			lockedAccounts = append(lockedAccounts, initialReopen.accountIDs...)
			if in.Decision == model.MatchReviewRelease && row.MeasureID != nil {
				pending, err := pendingReviewAccounts(ctx, q, append([]store.SellerMeasure{target}, closure.measures...))
				if err != nil {
					return err
				}
				lockedAccounts = append(lockedAccounts, pending...)
			}
			lockedAccounts = sortedUniqueAccounts(lockedAccounts)
			identityLocked := source.Kind == string(model.MeasureTermination)
			if row.MeasureID != nil && target.Kind == string(model.MeasureTermination) {
				identityLocked = true
			}
			for _, item := range closure.measures {
				identityLocked = identityLocked || item.Kind == string(model.MeasureTermination)
			}
			if identityLocked {
				for _, accountID := range lockedAccounts {
					if _, err := s.d.Identity.LockAccount(ctx, accountID); err != nil {
						return err
					}
				}
			}
			if identityLocked {
				if err := s.lockStoreClosures(ctx, q, lockedAccounts); err != nil {
					return err
				}
			}
			if err := stint.LockAccounts(ctx, q, lockedAccounts); err != nil {
				return err
			}
			measureRows := []store.SellerMeasure{source}
			if row.MeasureID != nil {
				measureRows = append(measureRows, target)
			}
			measureRows = append(measureRows, closure.measures...)
			lockIDs := sortedUniqueUUIDs(append(measureIDs(measureRows), initialReopen.measureIDs...))
			locked, err := q.MeasuresByIDs(ctx, lockIDs)
			if err != nil {
				return err
			}
			if !sameMeasureIDs(lockIDs, measureIDs(locked)) {
				return errScopeChanged
			}
			byID := make(map[uuid.UUID]store.SellerMeasure, len(locked))
			for _, item := range locked {
				byID[item.ID] = item
			}
			source = byID[source.ID]
			if row.MeasureID != nil {
				target = byID[target.ID]
			}
			if in.Decision == model.MatchReviewRelease && row.MeasureID != nil {
				candidates := append([]store.SellerMeasure{target}, closure.measures...)
				before := measureIDs(candidates)
				refreshed, err := s.cascadeClosure(ctx, q, target, true)
				if err != nil {
					return err
				}
				after := measureIDs(append([]store.SellerMeasure{target}, refreshed.measures...))
				if !sameMeasureIDs(before, after) {
					return errScopeChanged
				}
				closure = refreshed
				candidates = append([]store.SellerMeasure{target}, closure.measures...)
				refreshedReopen, err := s.discoverReopenTargets(ctx, q, candidates)
				if err != nil {
					return err
				}
				if !containsUUIDs(lockIDs, refreshedReopen.measureIDs) || !containsAccounts(lockedAccounts, refreshedReopen.accountIDs) {
					return errScopeChanged
				}
				for _, id := range refreshedReopen.measureIDs {
					item, ok := byID[id]
					if !ok || item.Status != string(model.MeasureStatusEnforced) {
						return errScopeChanged
					}
				}
				refreshedPending, err := pendingReviewAccounts(ctx, q, candidates)
				if err != nil {
					return err
				}
				if !containsAccounts(lockedAccounts, refreshedPending) {
					return errScopeChanged
				}
				initialReopen = refreshedReopen
			}
			lockedReview, err := q.MatchReviewByID(ctx, in.ReviewID)
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.ForUser(apperr.KindNotFound, text.MeasureReviewItemNotFound())
			}
			if err != nil {
				return err
			}
			if lockedReview.Version != in.ExpectedVersion {
				return apperr.DeveloperOnly(apperr.KindVersionConflict, "review item was modified")
			}
			if lockedReview.Status != string(model.MatchReviewOpen) {
				return apperr.ForUser(apperr.KindFailedPrecondition, text.MeasureReviewItemClosed())
			}
			wasLowConfidence := lockedReview.MeasureID == nil
			evidenceOwner := lockedReview.EvidenceOwnerKind
			if lockedReview.MeasureID != nil {
				requests, err := q.RequestsByMeasures(ctx, []uuid.UUID{*lockedReview.MeasureID})
				if err != nil {
					return err
				}
				for _, request := range requests {
					if request.Kind == string(model.RequestKindAppeal) && request.State == string(model.RequestPending) {
						return apperr.ForUser(apperr.KindFailedPrecondition, text.ActionUnavailableAppealPending())
					}
				}
			}
			adminID := in.Actor.AdminID
			now := s.now()
			var resolvedMeasure *model.Measure
			if in.Decision == model.MatchReviewRelease {
				open := lockedReview
				closeReview := func(ctx context.Context) error {
					if open.MeasureID != nil && note != nil {
						if _, err := q.InsertGovernanceNote(ctx, store.InsertGovernanceNoteParams{NoteID: uuid.NewV7(), MeasureID: open.MeasureID, AdminID: adminID, Body: *note, Now: now}); err != nil {
							return err
						}
					}
					updated, err := q.CloseMatchReview(ctx, store.CloseMatchReviewParams{ID: open.ID, Status: string(model.MatchReviewReleased), AdminID: &adminID, Now: &now})
					if err != nil {
						return err
					}
					lockedReview = updated
					return nil
				}
				if open.MeasureID != nil {
					scope := revokeScope{
						accounts: revokeAccounts, lockedAccounts: lockedAccounts, identity: identityLocked,
						descendants: closure.measures, rootFindings: closure.rootFindings,
						cascadeFindings: closure.cascadeFindings, reopenReviewIDs: initialReopen.reviewIDs,
					}
					plan, err := s.planRevoke(ctx, q, scope, target, now)
					if err != nil {
						return err
					}
					revoked, err := s.revoke(ctx, q, plan, target, model.MeasureActor{AdminID: &adminID}, model.RevokeAdminCorrection, now, &open, closeReview)
					if err != nil {
						return err
					}
					measure, err := s.readRow(ctx, q, revoked, detailAdmin, now)
					if err != nil {
						return err
					}
					resolvedMeasure = &measure
				} else {
					if err := events.Publish(ctx, s.d.Events, closedNotice(open, model.MatchReviewReleased, now)); err != nil {
						return err
					}
					if err := closeReview(ctx); err != nil {
						return err
					}
				}
			} else {
				measure, err := s.confirmMatchReview(ctx, q, lockedReview, source, in, statement, note, adminID, now)
				if err != nil {
					return err
				}
				resolvedMeasure = measure
				var measureID *uuid.UUID
				if measure != nil {
					measureID = &measure.ID
				}
				updated, err := q.CloseMatchReview(ctx, store.CloseMatchReviewParams{ID: lockedReview.ID, MeasureID: measureID, Status: string(model.MatchReviewConfirmed), AdminID: &adminID, Now: &now})
				if err != nil {
					return err
				}
				lockedReview = updated
				if err := events.Publish(ctx, s.d.Events, model.MatchReviewClosed{
					EventID: uuid.NewV7(), OccurredAt: now, ReviewID: lockedReview.ID, StoreID: lockedReview.StoreID,
					AccountID: lockedReview.AccountID, Content: model.ContentRef{Kind: contentkind.Kind(lockedReview.ContentKind), ID: lockedReview.ContentID},
					Status: model.MatchReviewConfirmed, MeasureID: measureID, EvidenceRef: model.EvidenceRefOf(lockedReview.EvidenceOwnerKind, lockedReview.EvidenceSnapshotID),
				}); err != nil {
					return err
				}
			}
			detail := map[string]any{"decision": string(in.Decision)}
			if note != nil {
				detail["note"] = *note
			}
			if err := s.d.Audit.Record(ctx, adminaudit.Entry{Actor: in.Actor, TargetType: "match_review", TargetID: lockedReview.ID.String(), Detail: detail}); err != nil {
				return err
			}
			if wasLowConfidence && evidenceOwner != nil {
				owner, ok := preservationOwner(model.EvidenceOwnerKind(*evidenceOwner))
				if !ok {
					return errors.New("seller/measure: unknown match review evidence owner")
				}
				if err := s.pres.Release(ctx, owner, preservation.Holder{Kind: preservation.HolderMatchReview, ID: lockedReview.ID}); err != nil {
					return err
				}
			}
			resolved, err := s.getMatchReview(ctx, q, lockedReview.ID)
			if err != nil {
				return err
			}
			result = model.ResolveMatchReviewResult{Review: resolved, Measure: resolvedMeasure}
			return nil
		})
	})
	return result, err
}

func (s *Service) confirmMatchReview(ctx context.Context, q *store.Queries, review store.SellerMatchReview, source store.SellerMeasure, in model.ResolveMatchReviewInput, statement, note *string, adminID int64, now time.Time) (*model.Measure, error) {
	if source.LeadFindingID == nil {
		return nil, apperr.ForUser(apperr.KindFailedPrecondition, text.MeasureTakedownNoPrimaryFinding())
	}
	lead, err := q.ViolationByID(ctx, *source.LeadFindingID)
	if err != nil {
		return nil, err
	}
	rootCategory := policy.Category(lead.Category)
	rootSeverity := model.Severity(lead.Severity)
	if lead.EscalatedFrom != nil {
		rootSeverity = model.Severity(*lead.EscalatedFrom)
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
		derivation := model.MeasureDerivationContentMatch
		automatedDecision := model.AutomatedDecisionNot
		lockedStore, err := q.StoreByID(ctx, review.StoreID)
		if err != nil {
			return nil, model.Error(ctx, err)
		}
		var evidenceRef *model.EvidenceSnapshotRef
		if review.EvidenceOwnerKind != nil && review.EvidenceSnapshotID != nil {
			evidenceRef = &model.EvidenceSnapshotRef{OwnerKind: model.EvidenceOwnerKind(*review.EvidenceOwnerKind), SnapshotID: *review.EvidenceSnapshotID}
		}
		created, err := s.create(ctx, q, model.CreateMeasureInput{
			AdminID: adminID, StoreID: review.StoreID, Kind: model.MeasureContentTakedown, StatementToSeller: statementText,
			Violation:            &model.ViolationBasis{Finding: &model.NewFinding{Category: category, Severity: severity}},
			Takedown:             &model.ContentTakedown{Contents: []model.TakedownContent{{ContentRef: model.ContentRef{Kind: contentKind, ID: review.ContentID}, EvidenceRef: evidenceRef}}},
			DerivedFromMeasureID: &review.SourceMeasureID, Derivation: &derivation, AutomatedDetection: true,
			AutomatedDecision: &automatedDecision,
		}, nil, model.MeasureActor{AdminID: &adminID}, false, &lockedStore)
		if err != nil {
			return nil, err
		}
		if note != nil {
			if _, err := q.InsertGovernanceNote(ctx, store.InsertGovernanceNoteParams{NoteID: uuid.NewV7(), MeasureID: &created.Measure.ID, AdminID: adminID, Body: *note, Now: now}); err != nil {
				return nil, err
			}
		}
		measure := created.Measure
		return &measure, nil
	}

	owned, err := q.OriginFindings(ctx, *review.MeasureID)
	if err != nil {
		return nil, err
	}
	target, err := q.MeasureByID(ctx, *review.MeasureID)
	if err != nil {
		return nil, err
	}
	if target.Status != string(model.MeasureStatusEnforced) {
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
		nextStatement := target.StatementToSeller
		if statement != nil && *statement != target.StatementToSeller {
			if current.Appeal() != nil {
				return nil, apperr.ForUser(apperr.KindFailedPrecondition, text.ActionUnavailableRequestPendingFrozenUpdateStatement())
			}
			nextStatement = *statement
		}
		if _, err := s.d.ContentMatch.UpdateMeasureEndsAt(ctx, s.d.DB.Conn(ctx), target.ID, target.CurrentRevision+1, target.EndsAt); err != nil {
			return nil, err
		}
		finding, err := q.InsertViolation(ctx, store.InsertViolationParams{
			ID: uuid.NewV7(), StoreID: target.StoreID, AccountID: target.AccountID, Category: string(category), Severity: string(severity),
			EscalatedFrom: (*string)(escalatedFrom), OriginMeasureID: target.ID, AdminID: adminID, Now: now,
		})
		if err != nil {
			return nil, err
		}
		if err := q.InsertMeasureFinding(ctx, store.InsertMeasureFindingParams{MeasureID: target.ID, ViolationID: finding.ID}); err != nil {
			return nil, err
		}
		updated, err := q.ConfirmContentMatchMeasure(ctx, store.ConfirmContentMatchMeasureParams{
			LeadFindingID: &finding.ID, StatementToSeller: nextStatement, Now: now, AdminID: adminID, ID: target.ID, ExpectedVersion: target.Version,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errMeasureVersion()
		}
		if err != nil {
			return nil, err
		}
		if err := events.Publish(ctx, s.d.Events, model.MeasureRevised{EventID: uuid.NewV7(), OccurredAt: now, MeasureID: target.ID, StoreID: target.StoreID, AccountID: target.AccountID, Revision: updated.CurrentRevision, EndsAt: updated.EndsAt}); err != nil {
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
		if statement != nil && *statement != target.StatementToSeller {
			if current.Appeal() != nil {
				return nil, apperr.ForUser(apperr.KindFailedPrecondition, text.ActionUnavailableRequestPendingFrozenUpdateStatement())
			}
			if _, err := s.d.ContentMatch.UpdateMeasureEndsAt(ctx, s.d.DB.Conn(ctx), target.ID, target.CurrentRevision+1, target.EndsAt); err != nil {
				return nil, err
			}
			updated, err := q.AdvanceMeasureRevision(ctx, store.AdvanceMeasureRevisionParams{ID: target.ID, ExpectedVersion: target.Version, StatementToSeller: *statement, EndsAt: target.EndsAt, AdminID: &adminID, Now: now})
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, errMeasureVersion()
			}
			if err != nil {
				return nil, err
			}
			if err := events.Publish(ctx, s.d.Events, model.MeasureRevised{EventID: uuid.NewV7(), OccurredAt: now, MeasureID: target.ID, StoreID: target.StoreID, AccountID: target.AccountID, Revision: updated.CurrentRevision, EndsAt: updated.EndsAt}); err != nil {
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

func (s *Service) selectMatchCategoryAndSeverity(contentKind contentkind.Kind, rootCategory policy.Category, rootSeverity model.Severity, in model.ResolveMatchReviewInput) (policy.Category, model.Severity, error) {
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
	} else if !slices.Contains(model.SeverityValues(), severity) {
		return "", "", apperr.ForUser(apperr.KindInvalidInput, text.MeasureSeverityInvalid()).On("Severity")
	}
	return category, severity, nil
}

func (s *Service) resolveMatchCategoryAndSeverityWithEscalationApplied(ctx context.Context, q *store.Queries, accountID int64, contentKind contentkind.Kind, rootCategory policy.Category, rootSeverity model.Severity, in model.ResolveMatchReviewInput, now time.Time) (policy.Category, model.Severity, *model.Severity, error) {
	category, severity, err := s.selectMatchCategoryAndSeverity(contentKind, rootCategory, rootSeverity, in)
	if err != nil {
		return "", "", nil, err
	}
	severity, escalatedFrom, err := escalate(ctx, q, accountID, severity, now)
	return category, severity, escalatedFrom, err
}
