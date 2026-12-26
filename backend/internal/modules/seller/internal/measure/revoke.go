package measure

import (
	"context"
	"errors"
	"slices"
	"sort"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func (s *Service) Revoke(ctx context.Context, in model.RevokeMeasureInput) (model.Measure, error) {
	actor := in.Revoker
	if actor.AdminID == nil && actor.SystemCause == nil {
		adminID := in.AdminID
		actor.AdminID = &adminID
	} else if in.AdminID != 0 {
		return model.Measure{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "only one revoker can be set").On("Revoker")
	}
	if (actor.AdminID == nil) == (actor.SystemCause == nil) {
		return model.Measure{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "a revoker is required").On("Revoker")
	}
	if actor.AdminID != nil {
		if err := model.Positive(*actor.AdminID); err != nil {
			return model.Measure{}, err
		}
	} else if !slices.Contains(model.MeasureSystemCauseValues(), *actor.SystemCause) {
		return model.Measure{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "system revoke reason is invalid").On("Revoker")
	}
	if in.ExpectedVersion <= 0 {
		return model.Measure{}, errExpectedVersion()
	}
	if err := model.OneOf(in.Reason, model.ManualRevokeReasonValues(), "Reason", apperr.ForUser(apperr.KindInvalidInput, text.MeasureRevokeReasonInvalid())); err != nil {
		return model.Measure{}, err
	}
	var result model.Measure
	err := s.retryScope(ctx, func() error {
		return s.d.DB.InTx(ctx, func(ctx context.Context) error {
			q := store.New(s.d.DB.Conn(ctx))
			now := s.now()
			scope, row, err := s.lockForRevoke(ctx, q, in.MeasureID, in.RevokeFindings, lockAlso{})
			if err != nil {
				return err
			}
			if row.Version != in.ExpectedVersion {
				return errMeasureVersion()
			}
			current, err := s.readRow(ctx, q, row, detailList, now)
			if err != nil {
				return err
			}
			if !current.CanRevoke() {
				return errActionUnavailable(current, model.MeasureActionRevoke)
			}
			if in.RevokeFindings && !current.CanRevokeFindings() {
				return apperr.ForUser(apperr.KindInvalidInput, text.MeasureNoRevocableFinding()).On("RevokeFindings")
			}
			plan, err := s.planRevoke(ctx, q, scope, row, now)
			if err != nil {
				return err
			}
			revoked, err := s.revoke(ctx, q, plan, row, actor, in.Reason, now, nil, nil)
			if err != nil {
				return err
			}
			result, err = s.readRow(ctx, q, revoked, detailAdmin, now)
			return err
		})
	})
	return result, err
}

var errScopeChanged = errors.New("seller/measure：要鎖的帳號範圍變了")

func (s *Service) retryScope(ctx context.Context, run func() error) error {
	var err error
	for range 5 {
		if err = run(); !errors.Is(err, errScopeChanged) {
			return err
		}
	}
	return apperr.ForUser(apperr.KindUnavailable, text.MeasureRetryExhausted(uitext.LocaleFrom(ctx)))
}

type revokeScope struct {
	accounts        []int64
	lockedAccounts  []int64
	identity        bool
	descendants     []store.SellerMeasure
	rootFindings    []uuid.UUID
	cascadeFindings []uuid.UUID
	reopenReviewIDs []uuid.UUID
}

func (sc revokeScope) covers(accountID int64) bool {
	return slices.Contains(sc.lockedAccounts, accountID)
}

type reopenTargets struct {
	reviewIDs  []uuid.UUID
	measureIDs []uuid.UUID
	accountIDs []int64
}

func sortedUniqueUUIDs(ids []uuid.UUID) []uuid.UUID {
	ids = slices.Clone(ids)
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return a.Compare(b) })
	return slices.Compact(ids)
}

func sortedUniqueAccounts(ids []int64) []int64 {
	ids = slices.Clone(ids)
	slices.Sort(ids)
	return slices.Compact(ids)
}

func containsUUIDs(haystack, needles []uuid.UUID) bool {
	for _, id := range needles {
		if !slices.Contains(haystack, id) {
			return false
		}
	}
	return true
}

func containsAccounts(haystack, needles []int64) bool {
	for _, id := range needles {
		if !slices.Contains(haystack, id) {
			return false
		}
	}
	return true
}

func (s *Service) discoverReopenTargets(ctx context.Context, q *store.Queries, candidates []store.SellerMeasure) (reopenTargets, error) {
	var targets reopenTargets
	if s.d.ContentMatch == nil {
		return targets, nil
	}
	affectedIDs := measureIDs(candidates)
	eventIDs := make([]uuid.UUID, 0)
	seenEvents := make(map[uuid.UUID]bool)
	for _, measure := range candidates {
		if measure.Kind != string(model.MeasureContentTakedown) {
			continue
		}
		events, err := s.d.ContentMatch.MatchEventsByEntryMeasure(ctx, s.d.DB.Conn(ctx), measure.ID)
		if err != nil {
			return reopenTargets{}, err
		}
		for _, event := range events {
			if !seenEvents[event.ID] {
				seenEvents[event.ID] = true
				eventIDs = append(eventIDs, event.ID)
			}
		}
	}
	if len(eventIDs) == 0 {
		return targets, nil
	}
	eventIDs = sortedUniqueUUIDs(eventIDs)
	rows, err := q.ConfirmedMatchReviewsToReopenByEvents(ctx, store.ConfirmedMatchReviewsToReopenByEventsParams{
		EventIds: eventIDs, AffectedIds: affectedIDs,
	})
	if err != nil {
		return reopenTargets{}, err
	}
	storeIDs := make([]int64, len(rows))
	for i, row := range rows {
		storeIDs[i] = row.StoreID
	}
	stores, err := s.d.Stores.Stores(ctx, storeIDs)
	if err != nil {
		return reopenTargets{}, err
	}
	for _, row := range rows {
		if standing, ok := stores[row.StoreID]; !ok || standing.Retired() {
			continue
		}
		if row.MeasureID == nil {
			return reopenTargets{}, errors.New("seller: confirmed match review has no measure")
		}
		targets.reviewIDs = append(targets.reviewIDs, row.ID)
		targets.measureIDs = append(targets.measureIDs, *row.MeasureID, row.SourceMeasureID)
		targets.accountIDs = append(targets.accountIDs, row.AccountID, row.MeasureAccountID, row.SourceAccountID)
	}
	targets.reviewIDs = sortedUniqueUUIDs(targets.reviewIDs)
	targets.measureIDs = sortedUniqueUUIDs(targets.measureIDs)
	targets.accountIDs = sortedUniqueAccounts(targets.accountIDs)
	return targets, nil
}

type lockAlso struct {
	accounts []int64
	measures []store.SellerMeasure
}

func (s *Service) lockMeasureScope(ctx context.Context, q *store.Queries, accountIDs []int64, identity bool, lockIDs []uuid.UUID) (map[uuid.UUID]store.SellerMeasure, error) {
	if identity {
		for _, id := range accountIDs {
			if _, err := s.d.Identity.LockAccount(ctx, id); err != nil {
				return nil, err
			}
		}
		if err := s.lockStoreClosures(ctx, q, accountIDs); err != nil {
			return nil, err
		}
	}
	if err := s.d.Stores.LockAccountStores(ctx, accountIDs); err != nil {
		return nil, err
	}
	locked, err := q.MeasuresByIDs(ctx, lockIDs)
	if err != nil {
		return nil, err
	}
	if !sameMeasureIDs(lockIDs, measureIDs(locked)) {
		return nil, errScopeChanged
	}
	byID := make(map[uuid.UUID]store.SellerMeasure, len(locked))
	for _, item := range locked {
		byID[item.ID] = item
	}
	return byID, nil
}

func (s *Service) lockForRevoke(ctx context.Context, q *store.Queries, measureID uuid.UUID, revokeFindings bool, also lockAlso) (revokeScope, store.SellerMeasure, error) {
	current, err := q.MeasureByID(ctx, measureID)
	if errors.Is(err, pgx.ErrNoRows) {
		return revokeScope{}, current, errMeasureNotFound(ctx)
	}
	if err != nil {
		return revokeScope{}, current, err
	}
	initial, err := s.cascadeClosure(ctx, q, current, revokeFindings)
	if err != nil {
		return revokeScope{}, current, err
	}
	candidates := append([]store.SellerMeasure{current}, initial.measures...)
	initialReopen, err := s.discoverReopenTargets(ctx, q, candidates)
	if err != nil {
		return revokeScope{}, current, err
	}
	scope := revokeScope{accounts: []int64{current.AccountID}, identity: current.Kind == string(model.MeasureTermination)}
	for _, m := range initial.measures {
		scope.accounts = append(scope.accounts, m.AccountID)
		if m.Kind == string(model.MeasureTermination) {
			scope.identity = true
		}
	}
	scope.accounts = sortedUniqueAccounts(scope.accounts)
	initialPending, err := pendingReviewAccounts(ctx, q, candidates)
	if err != nil {
		return revokeScope{}, current, err
	}
	lockedAccounts := slices.Concat(scope.accounts, initialReopen.accountIDs, initialPending, also.accounts)
	for _, m := range also.measures {
		lockedAccounts = append(lockedAccounts, m.AccountID)
		if m.Kind == string(model.MeasureTermination) {
			scope.identity = true
		}
	}
	scope.lockedAccounts = sortedUniqueAccounts(lockedAccounts)
	lockIDs := sortedUniqueUUIDs(slices.Concat(measureIDs(candidates), initialReopen.measureIDs, measureIDs(also.measures)))
	lockedByID, err := s.lockMeasureScope(ctx, q, scope.lockedAccounts, scope.identity, lockIDs)
	if err != nil {
		return revokeScope{}, current, err
	}
	row, found := lockedByID[measureID]
	if !found {
		return revokeScope{}, current, errScopeChanged
	}
	closure, err := s.cascadeClosure(ctx, q, row, revokeFindings)
	if err != nil {
		return revokeScope{}, current, err
	}
	if !sameMeasureIDs(measureIDs(candidates), measureIDs(append([]store.SellerMeasure{row}, closure.measures...))) {
		return revokeScope{}, current, errScopeChanged
	}
	refreshedCandidates := append([]store.SellerMeasure{row}, closure.measures...)
	refreshedReopen, err := s.discoverReopenTargets(ctx, q, refreshedCandidates)
	if err != nil {
		return revokeScope{}, current, err
	}
	if !containsUUIDs(lockIDs, refreshedReopen.measureIDs) || !containsAccounts(scope.lockedAccounts, refreshedReopen.accountIDs) {
		return revokeScope{}, current, errScopeChanged
	}
	refreshedPending, err := pendingReviewAccounts(ctx, q, refreshedCandidates)
	if err != nil {
		return revokeScope{}, current, err
	}
	if !containsAccounts(scope.lockedAccounts, refreshedPending) {
		return revokeScope{}, current, errScopeChanged
	}
	for _, id := range refreshedReopen.measureIDs {
		item, ok := lockedByID[id]
		if !ok || item.Status != string(model.MeasureStatusEnforced) {
			return revokeScope{}, current, errScopeChanged
		}
	}
	scope.descendants = closure.measures
	scope.rootFindings = closure.rootFindings
	scope.cascadeFindings = closure.cascadeFindings
	scope.reopenReviewIDs = refreshedReopen.reviewIDs
	return scope, row, nil
}

type revokeClosure struct {
	measures        []store.SellerMeasure
	rootFindings    []uuid.UUID
	cascadeFindings []uuid.UUID
}

func (s *Service) cascadeClosure(ctx context.Context, q *store.Queries, root store.SellerMeasure, revokeRootFindings bool) (revokeClosure, error) {
	var closure revokeClosure
	measures := map[uuid.UUID]store.SellerMeasure{root.ID: root}
	visited := map[uuid.UUID]bool{}
	queue := []uuid.UUID{root.ID}
	rootFindings := map[uuid.UUID]bool{}
	cascadeFindings := map[uuid.UUID]bool{}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if visited[id] {
			continue
		}
		visited[id] = true
		owned, err := q.OriginFindings(ctx, id)
		if err != nil {
			return revokeClosure{}, err
		}
		var findingIDs []uuid.UUID
		for _, finding := range owned {
			findingIDs = append(findingIDs, finding.ID)
			if id == root.ID {
				if revokeRootFindings {
					rootFindings[finding.ID] = true
				}
			} else {
				cascadeFindings[finding.ID] = true
			}
		}
		if id != root.ID || revokeRootFindings {
			if len(findingIDs) > 0 {
				citing, err := q.MeasuresCitingFindings(ctx, store.MeasuresCitingFindingsParams{ViolationIds: findingIDs, ExceptID: id})
				if err != nil {
					return revokeClosure{}, err
				}
				for _, measure := range citing {
					if _, exists := measures[measure.ID]; !exists {
						measures[measure.ID] = measure
						queue = append(queue, measure.ID)
					}
				}
			}
		}
		derived, err := q.DerivedMeasuresOf(ctx, &id)
		if err != nil {
			return revokeClosure{}, err
		}
		for _, measure := range derived {
			if _, exists := measures[measure.ID]; !exists {
				measures[measure.ID] = measure
				queue = append(queue, measure.ID)
			}
		}
	}
	for id, measure := range measures {
		if id != root.ID {
			closure.measures = append(closure.measures, measure)
		}
	}
	sort.Slice(closure.measures, func(i, j int) bool { return closure.measures[i].ID.String() < closure.measures[j].ID.String() })
	closure.rootFindings = sortedFindingIDs(rootFindings)
	closure.cascadeFindings = sortedFindingIDs(cascadeFindings)
	return closure, nil
}

func sortedFindingIDs(ids map[uuid.UUID]bool) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(ids))
	for id := range ids {
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	return out
}

func sameMeasureIDs(left, right []uuid.UUID) bool {
	if len(left) != len(right) {
		return false
	}
	left = slices.Clone(left)
	right = slices.Clone(right)
	sort.Slice(left, func(i, j int) bool { return left[i].String() < left[j].String() })
	sort.Slice(right, func(i, j int) bool { return right[i].String() < right[j].String() })
	return slices.Equal(left, right)
}

type revokePlan struct {
	rootFindings    []uuid.UUID
	cascadeFindings []uuid.UUID
	cascaded        []store.SellerMeasure
	reopen          []int64
	accounts        []int64
	reopenReviewIDs []uuid.UUID
}

func (s *Service) planRevoke(ctx context.Context, q *store.Queries, scope revokeScope, row store.SellerMeasure, now time.Time) (revokePlan, error) {
	plan := revokePlan{
		rootFindings: scope.rootFindings, cascadeFindings: scope.cascadeFindings, cascaded: scope.descendants,
		accounts: slices.Clone(scope.accounts), reopenReviewIDs: slices.Clone(scope.reopenReviewIDs),
	}
	all := append([]store.SellerMeasure{row}, plan.cascaded...)
	for _, m := range all {
		if !scope.covers(m.AccountID) || m.Kind == string(model.MeasureTermination) && !scope.identity {
			return plan, errScopeChanged
		}
	}
	revokingIDs := measureIDs(all)
	planned := map[int64]bool{}
	for _, m := range all {
		if m.Kind != string(model.MeasureTermination) || planned[m.AccountID] {
			continue
		}
		planned[m.AccountID] = true
		storeID, err := s.d.Stores.ReopenPlan(ctx, m.AccountID, revokingIDs, now)
		if err != nil {
			return plan, err
		}
		if storeID != 0 {
			plan.reopen = append(plan.reopen, storeID)
		}
	}
	return plan, nil
}

func pendingReviewAccounts(ctx context.Context, q *store.Queries, measures []store.SellerMeasure) ([]int64, error) {
	rows, err := q.OpenMatchReviewsOfMeasures(ctx, measureIDs(measures))
	if err != nil {
		return nil, err
	}
	accounts := make([]int64, len(rows))
	for i, row := range rows {
		accounts[i] = row.AccountID
	}
	return sortedUniqueAccounts(accounts), nil
}

type contentRelease struct {
	event   model.ContentReleased
	revoked []model.MeasureRevoked
	updates []preservationUpdate
}

func (s *Service) revoke(ctx context.Context, q *store.Queries, plan revokePlan, row store.SellerMeasure, actor model.MeasureActor, reason model.RevokeReason, now time.Time, released *store.SellerMatchReview, ownRows func(context.Context) error) (store.SellerMeasure, error) {
	affected := append([]store.SellerMeasure{row}, plan.cascaded...)
	for _, m := range affected {
		if _, err := s.d.ContentMatch.RevokeMeasure(ctx, s.d.DB.Conn(ctx), m.ID); err != nil {
			return row, err
		}
	}
	release, reviewHolds, err := s.releaseContent(ctx, q, plan, affected, reason, released, now)
	if err != nil {
		return row, err
	}
	for _, m := range affected {
		lifted := m
		lifted.RevokedAt = &now
		if err := s.writeRestriction(ctx, lifted); err != nil {
			return row, err
		}
	}
	for _, m := range affected {
		if m.Kind != string(model.MeasureTermination) {
			continue
		}
		if err := s.d.Stores.ReleaseTermination(ctx, m.AccountID, m.ID); err != nil {
			return row, err
		}
		if err := s.releaseRevokedTerminationHolds(ctx, m.ID, m.AccountID); err != nil {
			return row, err
		}
	}
	for _, storeID := range plan.reopen {
		if err := s.d.Stores.Reopen(ctx, storeID, now); err != nil {
			return row, err
		}
	}
	for _, accountID := range plan.accounts {
		if err := s.d.Stores.Recompute(ctx, accountID, now); err != nil {
			return row, err
		}
	}
	for _, event := range release.revoked {
		if err := events.Publish(ctx, s.d.Events, event); err != nil {
			return row, err
		}
	}
	if ownRows != nil {
		if err := ownRows(ctx); err != nil {
			return row, err
		}
	}
	revoked, err := s.writeRevocation(ctx, q, plan, row, actor, reason, now, released)
	if err != nil {
		return revoked, err
	}
	for _, update := range release.updates {
		if err := s.pres.SetUntil(ctx, update.owner, update.holder, update.until); err != nil {
			return revoked, err
		}
	}
	for _, hold := range reviewHolds {
		if err := s.pres.Release(ctx, hold.owner, hold.holder); err != nil {
			return revoked, err
		}
	}
	return revoked, nil
}

func (s *Service) releaseContent(ctx context.Context, q *store.Queries, plan revokePlan, affected []store.SellerMeasure, reason model.RevokeReason, released *store.SellerMatchReview, now time.Time) (contentRelease, []preservationUpdate, error) {
	release := contentRelease{event: model.ContentReleased{EventID: uuid.NewV7(), OccurredAt: now}}
	for i, m := range affected {
		why := reason
		if i > 0 {
			why = model.RevokeCascaded
		}
		event, updates, err := s.revokedEvent(ctx, q, m, why, now)
		if err != nil {
			return release, nil, err
		}
		release.revoked = append(release.revoked, event)
		release.updates = append(release.updates, updates...)
		if len(event.Contents) > 0 {
			release.event.Measures = append(release.event.Measures, event)
		}
	}
	if released != nil {
		release.event.ReviewsClosed = append(release.event.ReviewsClosed, closedNotice(*released, model.MatchReviewReleased, now))
	}
	pending, err := q.OpenMatchReviewsOfMeasures(ctx, measureIDs(affected))
	if err != nil {
		return release, nil, err
	}
	var reviewHolds []preservationUpdate
	for _, review := range pending {
		if released != nil && review.ID == released.ID {
			continue
		}
		release.event.ReviewsClosed = append(release.event.ReviewsClosed, closedNotice(review, model.MatchReviewVoided, now))
		hold, ok, err := reviewHold(review)
		if err != nil {
			return release, nil, err
		}
		if ok {
			reviewHolds = append(reviewHolds, hold)
		}
	}
	if len(plan.reopenReviewIDs) > 0 {
		reopening, err := q.MatchReviewsByIDs(ctx, plan.reopenReviewIDs)
		if err != nil {
			return release, nil, err
		}
		for _, review := range reopening {
			opened := model.MatchReviewOpened{
				EventID: uuid.NewV7(), OccurredAt: now, ReviewID: review.ID, StoreID: review.StoreID, AccountID: review.AccountID,
				Content: contentkind.ContentRef{Kind: contentkind.Kind(review.ContentKind), ID: review.ContentID}, MeasureID: review.MeasureID, Reopened: true,
			}
			if ref := model.EvidenceRefOf(review.EvidenceOwnerKind, review.EvidenceSnapshotID); ref != nil {
				opened.EvidenceSnapshots = map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef{opened.Content: *ref}
			}
			release.event.ReviewsOpened = append(release.event.ReviewsOpened, opened)
		}
	}
	slices.SortStableFunc(release.event.ReviewsClosed, func(a, b model.MatchReviewClosed) int { return model.CompareContentNotice(a.Content, b.Content) })
	slices.SortStableFunc(release.event.ReviewsOpened, func(a, b model.MatchReviewOpened) int { return model.CompareContentNotice(a.Content, b.Content) })
	if len(release.event.Measures)+len(release.event.ReviewsClosed)+len(release.event.ReviewsOpened) == 0 {
		return release, reviewHolds, nil
	}
	return release, reviewHolds, events.Publish(ctx, s.d.Events, release.event)
}

func (s *Service) writeRevocation(ctx context.Context, q *store.Queries, plan revokePlan, row store.SellerMeasure, actor model.MeasureActor, reason model.RevokeReason, now time.Time, released *store.SellerMatchReview) (store.SellerMeasure, error) {
	affected := append([]store.SellerMeasure{row}, plan.cascaded...)
	ids := sortedUniqueUUIDs(measureIDs(affected))
	adminID, systemCause := revokerArgs(actor)
	revoked, err := q.RevokeMeasure(ctx, store.RevokeMeasureParams{ID: row.ID, ExpectedVersion: row.Version, Reason: string(reason), AdminID: adminID, SystemCause: systemCause, Now: now})
	if errors.Is(err, pgx.ErrNoRows) {
		return revoked, errMeasureVersion()
	}
	if err != nil {
		return revoked, err
	}
	written := []store.SellerMeasure{revoked}
	if len(plan.cascaded) > 0 {
		cascaded, err := q.CascadeRevokeMeasures(ctx, store.CascadeRevokeMeasuresParams{
			Ids: measureIDs(plan.cascaded), Reason: string(model.RevokeCascaded), AdminID: adminID, SystemCause: systemCause,
			CascadeFromMeasureID: row.ID, Now: now,
		})
		if err != nil {
			return revoked, err
		}
		written = append(written, cascaded...)
	}
	if len(plan.rootFindings) > 0 {
		if _, err := q.RevokeViolations(ctx, store.RevokeViolationsParams{
			Ids: plan.rootFindings, Reason: string(reason), AdminID: adminID, SystemCause: systemCause, Now: now,
		}); err != nil {
			return revoked, err
		}
	}
	if len(plan.cascadeFindings) > 0 {
		if _, err := q.RevokeViolations(ctx, store.RevokeViolationsParams{
			Ids: plan.cascadeFindings, Reason: string(model.RevokeCascaded), AdminID: adminID, SystemCause: systemCause,
			CascadeFromMeasureID: &row.ID, Now: now,
		}); err != nil {
			return revoked, err
		}
	}
	var skip *uuid.UUID
	if released != nil {
		skip = &released.ID
	}
	if _, err := q.VoidOpenMatchReviews(ctx, store.VoidOpenMatchReviewsParams{AffectedIds: ids, SkipID: skip, AdminID: adminID, SystemCause: systemCause, Now: &now}); err != nil {
		return revoked, err
	}
	if len(plan.reopenReviewIDs) > 0 {
		if _, err := s.reopenReviews(ctx, q, plan.reopenReviewIDs, now); err != nil {
			return revoked, err
		}
	}
	return revoked, s.closePendingOfRevoked(ctx, q, written, actor.AdminID, now)
}

func (s *Service) reopenReviews(ctx context.Context, q *store.Queries, ids []uuid.UUID, now time.Time) ([]store.SellerMatchReview, error) {
	if s.d.Calendar == nil {
		return nil, errors.New("seller: reopening content-match reviews requires Calendar")
	}
	calendar, err := s.d.Calendar.Load(ctx)
	if err != nil {
		return nil, err
	}
	dueAt, ok := calendar.AddBusinessDays(now, 2)
	if !ok {
		return nil, model.ErrCalendarCoverage
	}
	locked, err := q.LockMatchReviewsForReopen(ctx, ids)
	if err != nil {
		return nil, err
	}
	if !slices.Equal(ids, locked) {
		return nil, errScopeChanged
	}
	return q.ReopenMatchReviewsByIDs(ctx, store.ReopenMatchReviewsByIDsParams{Ids: locked, OpenedAt: now, DueAt: dueAt})
}

func revokerArgs(actor model.MeasureActor) (*int64, *string) {
	if actor.AdminID != nil {
		return actor.AdminID, nil
	}
	if actor.SystemCause != nil {
		cause := string(*actor.SystemCause)
		return nil, &cause
	}
	return nil, nil
}

func (s *Service) closePendingOfRevoked(ctx context.Context, q *store.Queries, measures []store.SellerMeasure, adminID *int64, now time.Time) error {
	closed, err := q.CloseRequests(ctx, store.CloseRequestsParams{MeasureIds: measureIDs(measures), AdminID: adminID, Now: now})
	if err != nil {
		return err
	}
	return s.publishClosed(ctx, measures, closed, model.CloseCauseRevoked, now)
}

func (s *Service) closeEndedRemediations(ctx context.Context, q *store.Queries, measures []store.SellerMeasure, now time.Time) ([]store.SellerMeasureRequest, error) {
	closed, err := q.CloseEndedRemediations(ctx, measureIDs(measures))
	if err != nil {
		return nil, err
	}
	return closed, s.publishClosed(ctx, measures, closed, model.CloseCauseEnded, now)
}

func measureIDs(measures []store.SellerMeasure) []uuid.UUID {
	ids := make([]uuid.UUID, len(measures))
	for i, m := range measures {
		ids[i] = m.ID
	}
	return ids
}

func (s *Service) publishClosed(ctx context.Context, measures []store.SellerMeasure, closed []store.SellerMeasureRequest, cause model.RequestCloseCause, now time.Time) error {
	owners := make(map[uuid.UUID]store.SellerMeasure, len(measures))
	for _, m := range measures {
		owners[m.ID] = m
	}
	for _, request := range closed {
		owner := owners[request.MeasureID]
		if err := events.Publish(ctx, s.d.Events, model.MeasureRequestClosed{
			EventID: uuid.NewV7(), OccurredAt: now, MeasureID: owner.ID, RequestID: request.ID, Kind: model.RequestKind(request.Kind),
			Cause: cause, StoreID: owner.StoreID, AccountID: owner.AccountID,
		}); err != nil {
			return err
		}
	}
	return nil
}

type preservationUpdate struct {
	owner  preservation.Owner
	holder preservation.Holder
	until  time.Time
}

func (s *Service) revokedEvent(ctx context.Context, q *store.Queries, row store.SellerMeasure, reason model.RevokeReason, now time.Time) (model.MeasureRevoked, []preservationUpdate, error) {
	event := model.MeasureRevoked{
		EventID: uuid.NewV7(), OccurredAt: now, MeasureID: row.ID, StoreID: row.StoreID, AccountID: row.AccountID, Reason: reason,
	}
	var updates []preservationUpdate
	if row.Kind == string(model.MeasureContentTakedown) {
		contents, err := q.MeasureContentRefs(ctx, row.ID)
		if err != nil {
			return event, nil, err
		}
		owners := make(map[preservation.Owner]struct{})
		for _, c := range contents {
			ref := contentkind.ContentRef{Kind: contentkind.Kind(c.ContentKind), ID: c.ContentID}
			event.Contents = append(event.Contents, ref)
			if c.EvidenceOwnerKind != nil && c.EvidenceSnapshotID != nil {
				owner, ok := preservationOwner(contentkind.EvidenceOwnerKind(*c.EvidenceOwnerKind))
				if !ok {
					return event, nil, errors.New("seller/measure: unknown evidence owner")
				}
				owners[owner] = struct{}{}
				if event.EvidenceSnapshots == nil {
					event.EvidenceSnapshots = make(map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef)
				}
				event.EvidenceSnapshots[ref] = contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerKind(*c.EvidenceOwnerKind), SnapshotID: *c.EvidenceSnapshotID}
			}
		}
		until, found := retention.Until(retention.Applicable{Reason: retention.Appeal, From: now})
		if !found {
			return event, nil, errors.New("seller/measure: revoked evidence has no applicable retention period")
		}
		for owner := range owners {
			updates = append(updates, preservationUpdate{owner: owner, holder: preservation.Holder{Kind: preservation.HolderMeasure, ID: row.ID}, until: until})
		}
	}
	return event, updates, nil
}

func preservationOwner(owner contentkind.EvidenceOwnerKind) (preservation.Owner, bool) {
	switch owner {
	case contentkind.EvidenceOwnerSocial:
		return preservation.OwnerSocial, true
	case contentkind.EvidenceOwnerIM:
		return preservation.OwnerIM, true
	case contentkind.EvidenceOwnerReview:
		return preservation.OwnerReview, true
	case contentkind.EvidenceOwnerCatalog:
		return preservation.OwnerCatalog, true
	default:
		return "", false
	}
}

func (s *Service) lockStoreClosures(ctx context.Context, q *store.Queries, accountIDs []int64) error {
	var storeIDs []int64
	for _, accountID := range accountIDs {
		latest, err := s.d.Stores.LatestStore(ctx, accountID)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		storeIDs = append(storeIDs, latest.StoreID)
	}
	if len(storeIDs) == 0 {
		return nil
	}
	return s.d.Payment.LockStoreClosures(ctx, storeIDs)
}
