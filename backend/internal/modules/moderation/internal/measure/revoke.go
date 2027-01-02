package measure

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func (s *Service) Revoke(ctx context.Context, in sanction.RevokeMeasureInput) (sanction.Measure, error) {
	actor := in.Revoker
	if actor.AdminID == nil && actor.SystemCause == nil {
		adminID := in.AdminID
		actor.AdminID = &adminID
	} else if !in.AdminID.IsZero() {
		return sanction.Measure{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "only one revoker can be set").On("Revoker")
	}
	if (actor.AdminID == nil) == (actor.SystemCause == nil) {
		return sanction.Measure{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "a revoker is required").On("Revoker")
	}
	if actor.AdminID != nil {
		if err := sanction.NonNil(*actor.AdminID); err != nil {
			return sanction.Measure{}, err
		}
	} else if !slices.Contains(sanction.MeasureSystemCauseValues(), *actor.SystemCause) {
		return sanction.Measure{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "system revoke reason is invalid").On("Revoker")
	}
	if in.ExpectedVersion <= 0 {
		return sanction.Measure{}, errExpectedVersion()
	}
	if err := sanction.OneOf(in.Reason, sanction.ManualRevokeReasonValues(), "Reason", apperr.ForUser(apperr.KindInvalidInput, text.MeasureRevokeReasonInvalid())); err != nil {
		return sanction.Measure{}, err
	}
	var result sanction.Measure
	err := s.retryScope(ctx, func() error {
		lift, err := s.prepareMeasureLift(ctx, sanction.CorrectionRevoke, actor.AdminID, in.Correction, in.MeasureID, in.RevokeFindings)
		if err != nil {
			return err
		}
		return s.d.DB.InTx(ctx, func(ctx context.Context) error {
			q := store.New(s.d.DB.Conn(ctx))
			now := s.now()
			scope, row, err := s.lockForRevoke(ctx, q, in.MeasureID, in.RevokeFindings, lift.also())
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
				return errActionUnavailable(current, sanction.MeasureActionRevoke)
			}
			if in.RevokeFindings && !current.CanRevokeFindings() {
				return apperr.ForUser(apperr.KindInvalidInput, text.MeasureNoRevocableFinding()).On("RevokeFindings")
			}
			plan, err := s.planRevoke(ctx, q, scope, row, now)
			if err != nil {
				return err
			}
			if err := s.applyLift(ctx, q, lift, scope.lockedAccounts); err != nil {
				return err
			}
			plan.replacement = lift.replacing()
			revoked, err := s.revoke(ctx, q, plan, row, actor, in.Reason, now, nil, ownRows{})
			if err != nil {
				return err
			}
			if err := s.recordCorrection(ctx, q, lift, now); err != nil {
				return err
			}
			if result, err = s.readRow(ctx, q, revoked, detailAdmin, now); err != nil || actor.AdminID == nil {
				return err
			}
			return s.audit(ctx, *actor.AdminID, in.Action, row.ID, map[string]any{"reason": string(in.Reason), "revoke_findings": in.RevokeFindings})
		})
	})
	return result, err
}

type ownRows struct {
	review  func(context.Context) error
	request func(context.Context) error
}

func runOwnRows(ctx context.Context, write func(context.Context) error) error {
	if write == nil {
		return nil
	}
	return write(ctx)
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
	accounts        []ids.AccountID
	lockedAccounts  []ids.AccountID
	identity        bool
	descendants     []store.ModerationMeasure
	rootFindings    []uuid.UUID
	cascadeFindings []uuid.UUID
	reopenReviewIDs []ids.MatchReviewID
}

func (sc revokeScope) covers(accountID ids.AccountID) bool {
	return slices.Contains(sc.lockedAccounts, accountID)
}

type reopenTargets struct {
	reviewIDs  []ids.MatchReviewID
	measureIDs []ids.MeasureID
	accountIDs []ids.AccountID
}

func sortedUniqueIDs[I interface {
	comparable
	Compare(I) int
}](idList []I) []I {
	idList = slices.Clone(idList)
	slices.SortFunc(idList, func(a, b I) int { return a.Compare(b) })
	return slices.Compact(idList)
}

func sortedUniqueAccounts(matched []ids.AccountID) []ids.AccountID {
	matched = slices.Clone(matched)
	slices.SortFunc(matched, ids.AccountID.Compare)
	return slices.Compact(matched)
}

func containsIDs[I comparable](haystack, needles []I) bool {
	for _, id := range needles {
		if !slices.Contains(haystack, id) {
			return false
		}
	}
	return true
}

func containsAccounts(haystack, needles []ids.AccountID) bool {
	for _, id := range needles {
		if !slices.Contains(haystack, id) {
			return false
		}
	}
	return true
}

func (s *Service) discoverReopenTargets(ctx context.Context, q *store.Queries, candidates []store.ModerationMeasure) (reopenTargets, error) {
	var targets reopenTargets
	if s.d.ContentMatch == nil {
		return targets, nil
	}
	affectedIDs := measureIDs(candidates)
	eventIDs := make([]ids.MatchEventID, 0)
	seenEvents := make(map[ids.MatchEventID]bool)
	for _, measure := range candidates {
		if measure.Kind != string(sanction.MeasureContentTakedown) {
			continue
		}
		events, err := s.d.ContentMatch.MatchEventsByEntryMeasure(ctx, measure.ID)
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
	eventIDs = sortedUniqueIDs(eventIDs)
	rows, err := q.ConfirmedMatchReviewsToReopenByEvents(ctx, store.ConfirmedMatchReviewsToReopenByEventsParams{
		EventIds: ids.UUIDs(eventIDs), AffectedIds: ids.UUIDs(affectedIDs),
	})
	if err != nil {
		return reopenTargets{}, err
	}
	storeIDs := make([]ids.StoreID, len(rows))
	for i, row := range rows {
		storeIDs[i] = row.StoreID
	}
	stores, err := s.d.Stores.StoreStandings(ctx, storeIDs)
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
	targets.reviewIDs = sortedUniqueIDs(targets.reviewIDs)
	targets.measureIDs = sortedUniqueIDs(targets.measureIDs)
	targets.accountIDs = sortedUniqueAccounts(targets.accountIDs)
	return targets, nil
}

type lockAlso struct {
	accounts []ids.AccountID
	measures []store.ModerationMeasure
}

func (s *Service) lockMeasureScope(ctx context.Context, q *store.Queries, accountIDs []ids.AccountID, identity bool, lockIDs []ids.MeasureID) (map[ids.MeasureID]store.ModerationMeasure, error) {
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
	locked, err := q.MeasuresByIDs(ctx, ids.UUIDs(lockIDs))
	if err != nil {
		return nil, err
	}
	if !sameMeasureIDs(lockIDs, measureIDs(locked)) {
		return nil, errScopeChanged
	}
	byID := make(map[ids.MeasureID]store.ModerationMeasure, len(locked))
	for _, item := range locked {
		byID[item.ID] = item
	}
	return byID, nil
}

func (s *Service) lockForRevoke(ctx context.Context, q *store.Queries, measureID ids.MeasureID, revokeFindings bool, also lockAlso) (revokeScope, store.ModerationMeasure, error) {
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
	candidates := append([]store.ModerationMeasure{current}, initial.measures...)
	initialReopen, err := s.discoverReopenTargets(ctx, q, candidates)
	if err != nil {
		return revokeScope{}, current, err
	}
	scope := revokeScope{accounts: []ids.AccountID{current.AccountID}, identity: current.Kind == string(sanction.MeasureTermination)}
	for _, m := range initial.measures {
		scope.accounts = append(scope.accounts, m.AccountID)
		if m.Kind == string(sanction.MeasureTermination) {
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
		if m.Kind == string(sanction.MeasureTermination) {
			scope.identity = true
		}
	}
	scope.lockedAccounts = sortedUniqueAccounts(lockedAccounts)
	lockIDs := sortedUniqueIDs(slices.Concat(measureIDs(candidates), initialReopen.measureIDs, measureIDs(also.measures)))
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
	if !sameMeasureIDs(measureIDs(candidates), measureIDs(append([]store.ModerationMeasure{row}, closure.measures...))) {
		return revokeScope{}, current, errScopeChanged
	}
	refreshedCandidates := append([]store.ModerationMeasure{row}, closure.measures...)
	refreshedReopen, err := s.discoverReopenTargets(ctx, q, refreshedCandidates)
	if err != nil {
		return revokeScope{}, current, err
	}
	if !containsIDs(lockIDs, refreshedReopen.measureIDs) || !containsAccounts(scope.lockedAccounts, refreshedReopen.accountIDs) {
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
		if !ok || item.Status != string(sanction.MeasureStatusEnforced) {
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
	measures        []store.ModerationMeasure
	rootFindings    []uuid.UUID
	cascadeFindings []uuid.UUID
}

func (s *Service) cascadeClosure(ctx context.Context, q *store.Queries, root store.ModerationMeasure, revokeRootFindings bool) (revokeClosure, error) {
	var closure revokeClosure
	measures := map[ids.MeasureID]store.ModerationMeasure{root.ID: root}
	visited := map[ids.MeasureID]bool{}
	queue := []ids.MeasureID{root.ID}
	rootFindings := map[uuid.UUID]bool{}
	cascadeFindings := map[uuid.UUID]bool{}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if visited[id] {
			continue
		}
		visited[id] = true
		owned, err := q.OriginFindings(ctx, id.UUID())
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

func sortedFindingIDs(idList map[uuid.UUID]bool) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(idList))
	for id := range idList {
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	return out
}

func sameMeasureIDs(left, right []ids.MeasureID) bool {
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
	replacement     *replacement
	rootFindings    []uuid.UUID
	cascadeFindings []uuid.UUID
	cascaded        []store.ModerationMeasure
	reopen          []ids.StoreID
	accounts        []ids.AccountID
	reopenReviewIDs []ids.MatchReviewID
}

func (s *Service) planRevoke(ctx context.Context, q *store.Queries, scope revokeScope, row store.ModerationMeasure, now time.Time) (revokePlan, error) {
	plan := revokePlan{
		rootFindings: scope.rootFindings, cascadeFindings: scope.cascadeFindings, cascaded: scope.descendants,
		accounts: slices.Clone(scope.accounts), reopenReviewIDs: slices.Clone(scope.reopenReviewIDs),
	}
	all := append([]store.ModerationMeasure{row}, plan.cascaded...)
	for _, m := range all {
		if !scope.covers(m.AccountID) || m.Kind == string(sanction.MeasureTermination) && !scope.identity {
			return plan, errScopeChanged
		}
	}
	revokingIDs := measureIDs(all)
	planned := map[ids.AccountID]bool{}
	for _, m := range all {
		if m.Kind != string(sanction.MeasureTermination) || planned[m.AccountID] {
			continue
		}
		planned[m.AccountID] = true
		storeID, err := s.d.Stores.LockReopenPlan(ctx, m.AccountID, revokingIDs, now)
		if err != nil {
			return plan, err
		}
		if !storeID.IsZero() {
			plan.reopen = append(plan.reopen, storeID)
		}
	}
	return plan, nil
}

func pendingReviewAccounts(ctx context.Context, q *store.Queries, measures []store.ModerationMeasure) ([]ids.AccountID, error) {
	rows, err := q.OpenMatchReviewsOfMeasures(ctx, ids.UUIDs(measureIDs(measures)))
	if err != nil {
		return nil, err
	}
	accounts := make([]ids.AccountID, len(rows))
	for i, row := range rows {
		accounts[i] = row.AccountID
	}
	return sortedUniqueAccounts(accounts), nil
}

type contentRelease struct {
	releases []contentaction.Release
	closings []contentaction.ReviewClosing
	openings []contentaction.ReviewOpening
	revoked  []sanction.MeasureRevoked
	updates  []preservationUpdate
}

func (s *Service) revoke(ctx context.Context, q *store.Queries, plan revokePlan, row store.ModerationMeasure, actor sanction.MeasureActor, reason sanction.RevokeReason, now time.Time, released *store.ModerationMatchReview, rows ownRows) (store.ModerationMeasure, error) {
	affected := append([]store.ModerationMeasure{row}, plan.cascaded...)
	for _, m := range affected {
		if _, err := s.d.ContentMatch.RevokeMeasure(ctx, m.ID); err != nil {
			return row, err
		}
	}
	release, reviewHolds, err := s.releaseContent(ctx, q, plan, affected, reason, released, now)
	if err != nil {
		return row, err
	}
	if err := s.freezeReplacement(ctx, plan.replacement); err != nil {
		return row, err
	}
	if replacedBy := plan.replacement.replacedBy(); !replacedBy.IsZero() {
		release.revoked[0].ReplacedByMeasureID = replacedBy
	}
	for _, m := range affected {
		lifted := m
		lifted.RevokedAt = &now
		if err := s.writeRestriction(ctx, lifted); err != nil {
			return row, err
		}
	}
	for _, m := range affected {
		if m.Kind != string(sanction.MeasureTermination) {
			continue
		}
		if err := s.d.Stores.ReleaseTerminationClosing(ctx, m.AccountID, m.ID); err != nil {
			return row, err
		}
		if err := s.releaseRevokedTerminationHolds(ctx, m.ID, m.AccountID); err != nil {
			return row, err
		}
	}
	for _, storeID := range plan.reopen {
		if err := s.d.Stores.ReopenStore(ctx, storeID, now); err != nil {
			return row, err
		}
	}
	for _, accountID := range plan.accounts {
		if err := s.d.Stores.RecomputeSuspension(ctx, accountID, now); err != nil {
			return row, err
		}
	}
	for _, event := range release.revoked {
		if err := events.Publish(ctx, s.d.Events, event); err != nil {
			return row, err
		}
	}
	revoked, err := s.writeRevocation(ctx, q, plan, row, actor, reason, now, released, rows)
	if err != nil {
		return revoked, err
	}
	if err := db.BeforeCommit(ctx, func(ctx context.Context) error {
		for _, update := range release.updates {
			if err := s.pres.SetUntil(ctx, update.owner, update.holder, update.until); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return revoked, err
	}
	for _, hold := range reviewHolds {
		if err := s.pres.Release(ctx, hold.owner, hold.holder); err != nil {
			return revoked, err
		}
	}
	return revoked, s.placeReplacement(ctx, plan.replacement)
}

func (s *Service) releaseContent(ctx context.Context, q *store.Queries, plan revokePlan, affected []store.ModerationMeasure, reason sanction.RevokeReason, released *store.ModerationMatchReview, now time.Time) (contentRelease, []preservationUpdate, error) {
	release := contentRelease{}
	wasInForce := map[ids.AccountID][]ids.MeasureID{}
	for _, m := range affected {
		active, err := ActiveMeasureIDs(ctx, q, m.AccountID, now)
		if err != nil {
			return release, nil, err
		}
		wasInForce[m.AccountID] = active
	}
	for i, m := range affected {
		why := reason
		if i > 0 {
			why = sanction.RevokeCascaded
		}
		event, updates, err := s.revokedEvent(ctx, q, m, why, now)
		if err != nil {
			return release, nil, err
		}
		if event.Suspension, err = suspensionAfter(ctx, q, m.AccountID, wasInForce[m.AccountID], measureIDs(affected), m.ID, now); err != nil {
			return release, nil, err
		}
		release.revoked = append(release.revoked, event)
		release.updates = append(release.updates, updates...)
		if len(event.Contents) > 0 {
			release.releases = append(release.releases, contentaction.Release{MeasureID: event.MeasureID, Contents: event.Contents, EvidenceSnapshots: event.EvidenceSnapshots})
		}
	}
	if released != nil {
		release.closings = append(release.closings, closedNotice(*released, sanction.MatchReviewReleased))
	}
	pending, err := q.OpenMatchReviewsOfMeasures(ctx, ids.UUIDs(measureIDs(affected)))
	if err != nil {
		return release, nil, err
	}
	var reviewHolds []preservationUpdate
	for _, review := range pending {
		if released != nil && review.ID == released.ID {
			continue
		}
		release.closings = append(release.closings, closedNotice(review, sanction.MatchReviewVoided))
		hold, ok, err := reviewHold(review)
		if err != nil {
			return release, nil, err
		}
		if ok {
			reviewHolds = append(reviewHolds, hold)
		}
	}
	if len(plan.reopenReviewIDs) > 0 {
		reopening, err := q.MatchReviewsByIDs(ctx, ids.UUIDs(plan.reopenReviewIDs))
		if err != nil {
			return release, nil, err
		}
		for _, review := range reopening {
			opened := contentaction.ReviewOpening{
				ReviewID: review.ID, StoreID: review.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Kind(review.ContentKind), ID: review.ContentID},
			}
			if ref := sanction.EvidenceRefOf(review.EvidenceOwnerKind, review.EvidenceSnapshotID); ref != nil {
				opened.EvidenceSnapshots = map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef{opened.Content: *ref}
			}
			release.openings = append(release.openings, opened)
		}
	}
	slices.SortStableFunc(release.closings, func(a, b contentaction.ReviewClosing) int { return sanction.CompareContentNotice(a.Content, b.Content) })
	slices.SortStableFunc(release.openings, func(a, b contentaction.ReviewOpening) int { return sanction.CompareContentNotice(a.Content, b.Content) })
	if len(release.releases)+len(release.closings)+len(release.openings) == 0 {
		return release, reviewHolds, nil
	}
	return release, reviewHolds, s.d.Content.Release(ctx, release.releases, release.closings, release.openings)
}

func (s *Service) writeRevocation(ctx context.Context, q *store.Queries, plan revokePlan, row store.ModerationMeasure, actor sanction.MeasureActor, reason sanction.RevokeReason, now time.Time, released *store.ModerationMatchReview, rows ownRows) (store.ModerationMeasure, error) {
	affected := append([]store.ModerationMeasure{row}, plan.cascaded...)
	idList := sortedUniqueIDs(measureIDs(affected))
	adminID, systemCause := revokerArgs(actor)
	appealed, err := s.retain.CasesAffectedByAppealOf(ctx, idList)
	if err != nil {
		return store.ModerationMeasure{}, err
	}
	if len(appealed) > 0 {
		if appealed, err = q.LockCasesByID(ctx, ids.UUIDs(appealed)); err != nil {
			return store.ModerationMeasure{}, fmt.Errorf("moderation：鎖申覆影響的案件：%w", err)
		}
	}
	if len(plan.rootFindings) > 0 {
		if _, err := q.RevokeViolations(ctx, store.RevokeViolationsParams{
			Ids: plan.rootFindings, Reason: string(reason), AdminID: ids.UUIDPtr(adminID), SystemCause: systemCause, Now: now,
		}); err != nil {
			return store.ModerationMeasure{}, err
		}
	}
	if len(plan.cascadeFindings) > 0 {
		if _, err := q.RevokeViolations(ctx, store.RevokeViolationsParams{
			Ids: plan.cascadeFindings, Reason: string(sanction.RevokeCascaded), AdminID: ids.UUIDPtr(adminID), SystemCause: systemCause,
			CascadeFromMeasureID: ids.UUIDPtr(&row.ID), Now: now,
		}); err != nil {
			return store.ModerationMeasure{}, err
		}
	}
	revoked, err := q.RevokeMeasure(ctx, store.RevokeMeasureParams{ID: row.ID, ExpectedVersion: row.Version, Reason: string(reason), AdminID: ids.UUIDPtr(adminID), SystemCause: systemCause, Now: now})
	if errors.Is(err, pgx.ErrNoRows) {
		return revoked, errMeasureVersion()
	}
	if err != nil {
		return revoked, err
	}
	written := []store.ModerationMeasure{revoked}
	if len(plan.cascaded) > 0 {
		cascaded, err := q.CascadeRevokeMeasures(ctx, store.CascadeRevokeMeasuresParams{
			Ids: ids.UUIDs(measureIDs(plan.cascaded)), Reason: string(sanction.RevokeCascaded), AdminID: ids.UUIDPtr(adminID), SystemCause: systemCause,
			CascadeFromMeasureID: row.ID.UUID(), Now: now,
		})
		if err != nil {
			return revoked, err
		}
		written = append(written, cascaded...)
	}
	var skip *ids.MatchReviewID
	if released != nil {
		skip = &released.ID
	}
	if err := runOwnRows(ctx, rows.review); err != nil {
		return revoked, err
	}
	if _, err := q.VoidOpenMatchReviews(ctx, store.VoidOpenMatchReviewsParams{AffectedIds: ids.UUIDs(idList), SkipID: ids.UUIDPtr(skip), AdminID: ids.UUIDPtr(adminID), SystemCause: systemCause, Now: &now}); err != nil {
		return revoked, err
	}
	if len(plan.reopenReviewIDs) > 0 {
		if _, err := s.reopenReviews(ctx, q, plan.reopenReviewIDs, now); err != nil {
			return revoked, err
		}
	}
	if err := runOwnRows(ctx, rows.request); err != nil {
		return revoked, err
	}
	if err := s.closePendingOfRevoked(ctx, q, written, actor.AdminID, now); err != nil {
		return revoked, err
	}
	return revoked, s.retain.CasesSettled(ctx, appealed)
}

func (s *Service) reopenReviews(ctx context.Context, q *store.Queries, idList []ids.MatchReviewID, now time.Time) ([]store.ModerationMatchReview, error) {
	if s.d.Calendar == nil {
		return nil, errors.New("seller: reopening content-match reviews requires Calendar")
	}
	calendar, err := s.d.Calendar.Load(ctx)
	if err != nil {
		return nil, err
	}
	dueAt, ok := calendar.AddBusinessDays(now, 2)
	if !ok {
		return nil, sanction.ErrCalendarCoverage
	}
	locked, err := q.LockMatchReviewsForReopen(ctx, ids.UUIDs(idList))
	if err != nil {
		return nil, err
	}
	if !slices.Equal(idList, locked) {
		return nil, errScopeChanged
	}
	return q.ReopenMatchReviewsByIDs(ctx, store.ReopenMatchReviewsByIDsParams{Ids: ids.UUIDs(locked), OpenedAt: now, DueAt: dueAt})
}

func revokerArgs(actor sanction.MeasureActor) (*ids.AdminID, *string) {
	if actor.AdminID != nil {
		return actor.AdminID, nil
	}
	if actor.SystemCause != nil {
		cause := string(*actor.SystemCause)
		return nil, &cause
	}
	return nil, nil
}

func (s *Service) closePendingOfRevoked(ctx context.Context, q *store.Queries, measures []store.ModerationMeasure, adminID *ids.AdminID, now time.Time) error {
	closed, err := q.CloseRequests(ctx, store.CloseRequestsParams{MeasureIds: ids.UUIDs(measureIDs(measures)), AdminID: ids.UUIDPtr(adminID), Now: now})
	if err != nil {
		return err
	}
	return s.publishClosed(ctx, measures, closed, sanction.CloseCauseRevoked, now)
}

func (s *Service) closeEndedRemediations(ctx context.Context, q *store.Queries, measures []store.ModerationMeasure, now time.Time) ([]store.ModerationMeasureRequest, error) {
	closed, err := q.CloseEndedRemediations(ctx, ids.UUIDs(measureIDs(measures)))
	if err != nil {
		return nil, err
	}
	return closed, s.publishClosed(ctx, measures, closed, sanction.CloseCauseEnded, now)
}

func measureIDs(measures []store.ModerationMeasure) []ids.MeasureID {
	idList := make([]ids.MeasureID, len(measures))
	for i, m := range measures {
		idList[i] = m.ID
	}
	return idList
}

func (s *Service) publishClosed(ctx context.Context, measures []store.ModerationMeasure, closed []store.ModerationMeasureRequest, cause sanction.RequestCloseCause, now time.Time) error {
	owners := make(map[ids.MeasureID]store.ModerationMeasure, len(measures))
	for _, m := range measures {
		owners[m.ID] = m
	}
	for _, request := range closed {
		owner := owners[request.MeasureID]
		if err := events.Publish(ctx, s.d.Events, sanction.MeasureRequestClosed{
			EventID: uuid.NewV7(), OccurredAt: now, MeasureID: owner.ID, RequestID: request.ID, Kind: sanction.RequestKind(request.Kind),
			Cause: cause, StoreID: *owner.StoreID, AccountID: owner.AccountID,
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

func (s *Service) revokedEvent(ctx context.Context, q *store.Queries, row store.ModerationMeasure, reason sanction.RevokeReason, now time.Time) (sanction.MeasureRevoked, []preservationUpdate, error) {
	event := sanction.MeasureRevoked{
		EventID: uuid.NewV7(), OccurredAt: now, MeasureID: row.ID, StoreID: *row.StoreID, AccountID: row.AccountID, Reason: reason,
	}
	var updates []preservationUpdate
	if row.Kind == string(sanction.MeasureContentTakedown) {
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
			updates = append(updates, preservationUpdate{owner: owner, holder: preservation.Holder{Kind: preservation.HolderMeasure, ID: row.ID.UUID()}, until: until})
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

func (s *Service) lockStoreClosures(ctx context.Context, q *store.Queries, accountIDs []ids.AccountID) error {
	var storeIDs []ids.StoreID
	for _, accountID := range accountIDs {
		latest, err := s.d.Stores.LatestStoreStanding(ctx, accountID)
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
