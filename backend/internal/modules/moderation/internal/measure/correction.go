package measure

import (
	"context"
	"errors"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func correctionNotAllowed() error {
	return apperr.ForUser(apperr.KindInvalidInput, text.MeasureCorrectionReasonNotAllowed()).On("Correction")
}

func samplesChanged() error {
	return apperr.ForUser(apperr.KindVersionConflict, text.MeasureCorrectionSamplesChanged()).On("Correction.SeenSampleIDs")
}

func (s *Service) refuseCorrection(in sanction.CorrectionInput) error {
	if in.Reason != "" || len(in.SeenSampleIDs) > 0 {
		return correctionNotAllowed()
	}
	return nil
}

func validateCorrection(in sanction.CorrectionInput) error {
	if !slices.Contains(sanction.CorrectionReasonValues(), in.Reason) {
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureCorrectionReasonRequired()).On("Correction.Reason")
	}
	if in.Reason != sanction.CorrectionWrongSample && len(in.SeenSampleIDs) > 0 {
		return correctionNotAllowed()
	}
	return nil
}

func fromContentMatch(m store.ModerationMeasure) bool {
	return sanction.LiftReasonRequired(sanction.MeasureKind(m.Kind), (*sanction.MeasureDerivation)(m.Derivation))
}

type rematchHit struct {
	ref     contentkind.ContentRef
	hit     contentmatch.ContentHit
	sources []store.ModerationMeasure
	account ids.AccountID
}

type liftPlan struct {
	entry        sanction.CorrectionEntry
	reason       sanction.CorrectionReason
	adminID      ids.AdminID
	event        contentmatch.MatchEvent
	measureID    *ids.MeasureID
	reviewID     *ids.MatchReviewID
	seen         []ids.BankEntryID
	fallback     []ids.AccountID
	same         contentmatch.SameImageSamples
	replacement  *replacement
	reviewOnly   bool
	clearance    *ids.ImageClearanceID
	correctionID ids.MatchCorrectionID
}

func (p *liftPlan) wrongSample() bool {
	return p != nil && p.reason == sanction.CorrectionWrongSample
}

func (p *liftPlan) also() lockAlso {
	var also lockAlso
	if !p.wrongSample() {
		return also
	}
	also.accounts = slices.Clone(p.same.AccountIDs)
	if p.replacement != nil {
		also.accounts = append(also.accounts, p.replacement.hit.account)
		also.measures = slices.Clone(p.replacement.hit.sources)
	}
	return also
}

func (r *replacement) match() *rematchHit {
	if r == nil {
		return nil
	}
	return r.hit
}

func (p *liftPlan) replacing() *replacement {
	if p == nil {
		return nil
	}
	return p.replacement
}

type replacement struct {
	hit        *rematchHit
	reviewOnly bool
	measureID  ids.MeasureID
	evidence   contentkind.EvidenceSnapshotRef
}

func newReplacement(hit *rematchHit, reviewOnly bool) *replacement {
	if hit == nil {
		return nil
	}
	return &replacement{hit: hit, reviewOnly: reviewOnly, measureID: ids.New[ids.MeasureID](uuid.NewV7)}
}

func (r *replacement) takesDown() bool {
	return r != nil && !r.reviewOnly && contentmatch.Classify(r.hit.hit.PDQDistance, r.hit.hit.TitleJaccard) == contentmatch.MatchConfidenceHigh
}

func (r *replacement) replacedBy() ids.MeasureID {
	if !r.takesDown() {
		return ids.MeasureID{}
	}
	return r.measureID
}

func (s *Service) prepareMeasureLift(ctx context.Context, entry sanction.CorrectionEntry, adminID *ids.AdminID, in sanction.CorrectionInput, measureID ids.MeasureID, revokeFindings bool) (*liftPlan, error) {
	q := store.New(s.d.DB.Conn(ctx))
	row, err := q.MeasureByID(ctx, measureID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if adminID == nil || !fromContentMatch(row) {
		return nil, s.refuseCorrection(in)
	}
	if err := validateCorrection(in); err != nil {
		return nil, err
	}
	review, err := q.MatchReviewOfMeasure(ctx, measureID.UUID())
	if err != nil {
		return nil, measureReadError(ctx, err)
	}
	plan := &liftPlan{entry: entry, reason: in.Reason, adminID: *adminID, measureID: &row.ID, reviewID: &review.ID, seen: sortedUniqueIDs(in.SeenSampleIDs)}
	closure, err := s.cascadeClosure(ctx, q, row, revokeFindings)
	if err != nil {
		return nil, err
	}
	return plan, s.completeLift(ctx, q, plan, review.MatchEventID, append(measureIDs(closure.measures), row.ID))
}

func (s *Service) prepareReviewLift(ctx context.Context, adminID ids.AdminID, in sanction.CorrectionInput, reviewID ids.MatchReviewID) (*liftPlan, error) {
	q := store.New(s.d.DB.Conn(ctx))
	review, err := q.MatchReviewByID(ctx, reviewID.UUID())
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.ForUser(apperr.KindNotFound, text.MeasureReviewItemNotFound())
	}
	if err != nil {
		return nil, err
	}
	if review.Status != string(sanction.MatchReviewOpen) {
		return nil, nil
	}
	if err := validateCorrection(in); err != nil {
		return nil, err
	}
	plan := &liftPlan{
		entry: sanction.CorrectionReviewRelease, reason: in.Reason, adminID: adminID, measureID: review.MeasureID, reviewID: &review.ID,
		seen: sortedUniqueIDs(in.SeenSampleIDs), reviewOnly: review.MeasureID == nil,
	}
	var affected []ids.MeasureID
	if review.MeasureID != nil {
		row, err := q.MeasureByID(ctx, *review.MeasureID)
		if err != nil {
			return nil, measureReadError(ctx, err)
		}
		closure, err := s.cascadeClosure(ctx, q, row, true)
		if err != nil {
			return nil, err
		}
		affected = append(measureIDs(closure.measures), row.ID)
	}
	return plan, s.completeLift(ctx, q, plan, review.MatchEventID, affected)
}

func (s *Service) completeLift(ctx context.Context, q *store.Queries, plan *liftPlan, eventID ids.MatchEventID, affected []ids.MeasureID) error {
	event, err := s.d.ContentMatch.MatchEventByID(ctx, eventID)
	if err != nil {
		return err
	}
	plan.event = event
	if !plan.wrongSample() {
		return nil
	}
	if plan.fallback, err = hitFallbackAccounts(ctx, q, event); err != nil {
		return err
	}
	if plan.same, err = s.d.ContentMatch.SameImageSamples(ctx, event, plan.fallback); err != nil {
		return err
	}
	excluded, err := s.excludedSamples(ctx, sampleIDs(plan.same.Samples), affected)
	if err != nil {
		return err
	}
	next, err := s.rematch(ctx, q, contentkind.ContentRef{Kind: event.ContentKind, ID: event.ContentID}, excluded)
	plan.replacement = newReplacement(next, plan.reviewOnly)
	return err
}

func hitFallbackAccounts(ctx context.Context, q *store.Queries, event contentmatch.MatchEvent) ([]ids.AccountID, error) {
	source, err := q.MeasureByID(ctx, event.EntryMeasureID)
	if err != nil {
		return nil, measureReadError(ctx, err)
	}
	return []ids.AccountID{source.AccountID, event.OwnerAccountID}, nil
}

func sampleIDs(samples []contentmatch.Sample) []ids.BankEntryID {
	idList := make([]ids.BankEntryID, len(samples))
	for i, sample := range samples {
		idList[i] = sample.ID
	}
	return sortedUniqueIDs(idList)
}

func (s *Service) excludedSamples(ctx context.Context, disabled []ids.BankEntryID, affectedMeasures []ids.MeasureID) ([]ids.BankEntryID, error) {
	if len(affectedMeasures) == 0 {
		return disabled, nil
	}
	own, err := s.d.ContentMatch.SampleIDsOfMeasures(ctx, affectedMeasures)
	if err != nil {
		return nil, err
	}
	return append(slices.Clone(disabled), own...), nil
}

func (s *Service) rematch(ctx context.Context, q *store.Queries, ref contentkind.ContentRef, excluded []ids.BankEntryID) (*rematchHit, error) {
	hit, err := s.d.Content.MatchContent(ctx, ref, excluded)
	if err != nil || !hit.Found {
		return nil, err
	}
	standing, err := s.d.Stores.StoreStanding(ctx, hit.StoreID)
	if err != nil {
		return nil, err
	}
	if standing.Retired() {
		return nil, nil
	}
	root, entry, found, err := repostSource(ctx, q, hit.Candidate)
	if err != nil || !found || !repostSourceEnforced(root, entry) {
		return nil, err
	}
	return &rematchHit{ref: ref, hit: hit, sources: []store.ModerationMeasure{root, entry}, account: standing.AccountID}, nil
}

func (s *Service) verifyRematch(ctx context.Context, q *store.Queries, r *rematchHit, lockedAccounts []ids.AccountID) error {
	if r == nil {
		return nil
	}
	standing, err := s.d.Stores.StoreStanding(ctx, r.hit.StoreID)
	if err != nil {
		return err
	}
	root, entry, found, err := repostSource(ctx, q, r.hit.Candidate)
	if err != nil {
		return err
	}
	if standing.Retired() || !found || !repostSourceEnforced(root, entry) || !containsAccounts(lockedAccounts, []ids.AccountID{r.account, root.AccountID, entry.AccountID}) {
		return errScopeChanged
	}
	active, err := s.d.ContentMatch.SampleActive(ctx, r.hit.Candidate.ID)
	if err != nil {
		return err
	}
	if !active {
		return errScopeChanged
	}
	return nil
}

func (s *Service) freezeReplacement(ctx context.Context, r *replacement) error {
	if r == nil {
		return nil
	}
	evidence, current, err := s.d.Content.FreezeMatched(ctx, r.hit.ref, r.hit.hit.Identity)
	if err != nil {
		return err
	}
	if !current {
		return errScopeChanged
	}
	r.evidence = evidence
	return nil
}

func (s *Service) placeReplacement(ctx context.Context, r *replacement) error {
	if r == nil {
		return nil
	}
	hit := r.hit.hit
	result, err := s.replaceRepost(ctx, sanction.AssessRepostInput{
		StoreID: hit.StoreID, Content: r.hit.ref, Identity: hit.Identity, EvidenceRef: &r.evidence,
		Candidate: hit.Candidate, PDQDistance: hit.PDQDistance, TitleJaccard: hit.TitleJaccard, ContentAssetID: hit.ContentAssetID, ReviewOnly: r.reviewOnly,
	}, r.measureID)
	if err != nil {
		return err
	}
	if r.takesDown() && result.Action != sanction.AssessActionAutoTakedown {
		return errScopeChanged
	}
	return nil
}

func (s *Service) applyLift(ctx context.Context, q *store.Queries, p *liftPlan, lockedAccounts []ids.AccountID) error {
	if p == nil {
		return nil
	}
	if !p.wrongSample() {
		return s.d.ContentMatch.RecordRelease(ctx, p.event.ID)
	}
	same, err := s.d.ContentMatch.SameImageSamples(ctx, p.event, p.fallback)
	if err != nil {
		return err
	}
	if !containsAccounts(lockedAccounts, same.AccountIDs) {
		return errScopeChanged
	}
	idList := sampleIDs(same.Samples)
	if !slices.Equal(idList, p.seen) {
		return samplesChanged()
	}
	if err := s.verifyRematch(ctx, q, p.replacement.match(), lockedAccounts); err != nil {
		return err
	}
	p.correctionID = ids.New[ids.MatchCorrectionID](uuid.NewV7)
	if _, err := s.d.ContentMatch.DisableSamples(ctx, idList, p.correctionID); err != nil {
		return err
	}
	clearance := ids.New[ids.ImageClearanceID](uuid.NewV7)
	p.clearance, p.same = &clearance, same
	return s.d.ContentMatch.RecordClearance(ctx, contentmatch.Clearance{ID: clearance, Basis: same.Basis, AccountIDs: same.AccountIDs, AdminID: p.adminID})
}

func (s *Service) recordCorrection(ctx context.Context, q *store.Queries, p *liftPlan, now time.Time) error {
	if p == nil {
		return nil
	}
	id := p.correctionID
	if id.IsZero() {
		id = ids.New[ids.MatchCorrectionID](uuid.NewV7)
	}
	disabled := []ids.BankEntryID{}
	if p.wrongSample() {
		disabled = p.seen
		if disabled == nil {
			disabled = []ids.BankEntryID{}
		}
	}
	if err := q.InsertMatchCorrection(ctx, store.InsertMatchCorrectionParams{
		ID: id, Entry: string(p.entry), Reason: string(p.reason), MatchEventID: p.event.ID, MeasureID: p.measureID, MatchReviewID: p.reviewID,
		DisabledSampleIds: disabled, ClearanceID: p.clearance, AdminID: p.adminID, CreatedAt: now,
	}); err != nil {
		return err
	}
	if len(disabled) == 0 {
		return nil
	}
	return s.d.Jobs.Enqueue(ctx, sanction.ContentRematchArgs{CorrectionID: id}, nil)
}

type disabledSamples struct {
	correctionID ids.MatchCorrectionID
	samples      []contentmatch.Sample
}

func (d disabledSamples) ids() []ids.BankEntryID { return sampleIDs(d.samples) }

func (d disabledSamples) accounts() []ids.AccountID {
	accounts := make([]ids.AccountID, len(d.samples))
	for i, sample := range d.samples {
		accounts[i] = sample.OwnerAccountID
	}
	return accounts
}

func (s *Service) mayReassess(ctx context.Context, disabled disabledSamples, storeID ids.StoreID) (bool, error) {
	standing, err := s.d.Stores.StoreStanding(ctx, storeID)
	if err != nil || standing.Retired() {
		return false, err
	}
	still, err := s.d.ContentMatch.SamplesDisabledBy(ctx, disabled.correctionID)
	if err != nil {
		return false, err
	}
	if !slices.Equal(sampleIDs(still), disabled.ids()) {
		return false, errScopeChanged
	}
	return true, nil
}

func (s *Service) ReassessContent(ctx context.Context, ref contentkind.ContentRef, correctionID ids.MatchCorrectionID) error {
	return s.retryScope(ctx, func() error {
		q := store.New(s.d.DB.Conn(ctx))
		samples, err := s.d.ContentMatch.SamplesDisabledBy(ctx, correctionID)
		if err != nil || len(samples) == 0 {
			return err
		}
		disabled := disabledSamples{correctionID: correctionID, samples: samples}
		reviews, err := q.LiveMatchReviewsOfContent(ctx, store.LiveMatchReviewsOfContentParams{ContentKind: string(ref.Kind), ContentID: ref.ID})
		if err != nil {
			return err
		}
		for _, review := range reviews {
			if review.Status != string(sanction.MatchReviewConfirmed) {
				event, err := s.d.ContentMatch.MatchEventByID(ctx, review.MatchEventID)
				if err != nil {
					return err
				}
				if !slices.Contains(disabled.ids(), event.BankEntryID) {
					continue
				}
			}
			if err := s.reassessReview(ctx, q, ref, review, disabled); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) reassessReview(ctx context.Context, q *store.Queries, ref contentkind.ContentRef, review store.ModerationMatchReview, disabled disabledSamples) error {
	if review.MeasureID == nil {
		if review.Status != string(sanction.MatchReviewOpen) {
			return nil
		}
		return s.reassessPending(ctx, q, ref, review, disabled)
	}
	target, err := q.MeasureByID(ctx, *review.MeasureID)
	if err != nil {
		return measureReadError(ctx, err)
	}
	if review.Status == string(sanction.MatchReviewConfirmed) {
		return s.reopenIfOnlyDisabled(ctx, q, ref, review, target, disabled)
	}
	if target.Status != string(sanction.MeasureStatusEnforced) || target.Basis != string(sanction.BasisContract) {
		return nil
	}
	return s.reassessAutoTakedown(ctx, q, ref, review, target, disabled)
}

func (s *Service) reassessPending(ctx context.Context, q *store.Queries, ref contentkind.ContentRef, review store.ModerationMatchReview, disabled disabledSamples) error {
	source, err := q.MeasureByID(ctx, review.SourceMeasureID)
	if err != nil {
		return measureReadError(ctx, err)
	}
	next, err := s.rematch(ctx, q, ref, disabled.ids())
	if err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		measures := []store.ModerationMeasure{source}
		accounts := append(disabled.accounts(), review.AccountID, source.AccountID)
		if next != nil {
			measures = append(measures, next.sources...)
			accounts = append(accounts, next.account)
			for _, m := range next.sources {
				accounts = append(accounts, m.AccountID)
			}
		}
		accounts = sortedUniqueAccounts(accounts)
		if _, err := s.lockMeasureScope(ctx, q, accounts, false, sortedUniqueIDs(measureIDs(measures))); err != nil {
			return err
		}
		if proceed, err := s.mayReassess(ctx, disabled, review.StoreID); err != nil || !proceed {
			return err
		}
		current, err := q.MatchReviewByID(ctx, review.ID.UUID())
		if err != nil {
			return err
		}
		if current.Version != review.Version {
			return errScopeChanged
		}
		if err := s.verifyRematch(ctx, q, next, accounts); err != nil {
			return err
		}
		if err := s.d.Content.CloseMatchReview(ctx, closedNotice(current, sanction.MatchReviewVoided)); err != nil {
			return err
		}
		replacing := newReplacement(next, true)
		if err := s.freezeReplacement(ctx, replacing); err != nil {
			return err
		}
		now := s.now()
		cause := string(sanction.MeasureSystemCauseContentMatch)
		if _, err := q.CloseMatchReview(ctx, store.CloseMatchReviewParams{ID: current.ID.UUID(), Status: string(sanction.MatchReviewVoided), SystemCause: &cause, Now: &now}); err != nil {
			return err
		}
		if err := s.placeReplacement(ctx, replacing); err != nil {
			return err
		}
		return s.releaseReviewHold(ctx, current)
	})
}

func (s *Service) reassessAutoTakedown(ctx context.Context, q *store.Queries, ref contentkind.ContentRef, review store.ModerationMatchReview, target store.ModerationMeasure, disabled disabledSamples) error {
	pending, err := pendingAppeal(ctx, q, target.ID)
	if err != nil || pending {
		return err
	}
	closure, err := s.cascadeClosure(ctx, q, target, false)
	if err != nil {
		return err
	}
	excluded, err := s.excludedSamples(ctx, disabled.ids(), append(measureIDs(closure.measures), target.ID))
	if err != nil {
		return err
	}
	next, err := s.rematch(ctx, q, ref, excluded)
	if err != nil {
		return err
	}
	replacing := newReplacement(next, false)
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		also := lockAlso{accounts: append(disabled.accounts(), review.AccountID)}
		if next != nil {
			also.accounts = append(also.accounts, next.account)
			also.measures = next.sources
		}
		scope, row, err := s.lockForRevoke(ctx, q, target.ID, false, also)
		if err != nil {
			return err
		}
		if proceed, err := s.mayReassess(ctx, disabled, review.StoreID); err != nil || !proceed {
			return err
		}
		current, err := q.MatchReviewByID(ctx, review.ID.UUID())
		if err != nil {
			return err
		}
		if current.Version != review.Version || row.Version != target.Version {
			return errScopeChanged
		}
		if pending, err := pendingAppeal(ctx, q, row.ID); err != nil || pending {
			return err
		}
		if err := s.verifyRematch(ctx, q, next, scope.lockedAccounts); err != nil {
			return err
		}
		now := s.now()
		plan, err := s.planRevoke(ctx, q, scope, row, now)
		if err != nil {
			return err
		}
		plan.replacement = replacing
		cause := sanction.MeasureSystemCauseContentMatch
		_, err = s.revoke(ctx, q, plan, row, sanction.MeasureActor{SystemCause: &cause}, sanction.RevokeAdminCorrection, now, nil, ownRows{})
		return err
	})
}

func pendingAppeal(ctx context.Context, q *store.Queries, measureID ids.MeasureID) (bool, error) {
	requests, err := q.RequestsByMeasures(ctx, []uuid.UUID{measureID.UUID()})
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(requests, func(r store.ModerationMeasureRequest) bool {
		return r.Kind == string(sanction.RequestKindAppeal) && r.State == string(sanction.RequestPending)
	}), nil
}

func (s *Service) reopenIfOnlyDisabled(ctx context.Context, q *store.Queries, ref contentkind.ContentRef, review store.ModerationMatchReview, target store.ModerationMeasure, disabled disabledSamples) error {
	source, err := q.MeasureByID(ctx, review.SourceMeasureID)
	if err != nil {
		return measureReadError(ctx, err)
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		accounts := sortedUniqueAccounts(append(disabled.accounts(), review.AccountID, target.AccountID, source.AccountID))
		locked, err := s.lockMeasureScope(ctx, q, accounts, false, sortedUniqueIDs([]ids.MeasureID{target.ID, source.ID}))
		if err != nil {
			return err
		}
		if proceed, err := s.mayReassess(ctx, disabled, review.StoreID); err != nil || !proceed {
			return err
		}
		current, err := q.MatchReviewByID(ctx, review.ID.UUID())
		if err != nil {
			return err
		}
		if current.Version != review.Version || locked[target.ID].Status != string(sanction.MeasureStatusEnforced) {
			return errScopeChanged
		}
		chosen, all, err := s.chosenImagesDisabled(ctx, q, target.ID, *target.StoreID, ref, disabled.samples)
		if err != nil || chosen == 0 || !all {
			return err
		}
		opening := contentaction.ReviewOpening{ReviewID: current.ID, StoreID: current.StoreID, Content: ref}
		if evidence := sanction.EvidenceRefOf(current.EvidenceOwnerKind, current.EvidenceSnapshotID); evidence != nil {
			opening.EvidenceSnapshots = map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef{ref: *evidence}
		}
		if err := s.d.Content.Release(ctx, nil, nil, []contentaction.ReviewOpening{opening}); err != nil {
			return err
		}
		_, err = s.reopenReviews(ctx, q, []ids.MatchReviewID{current.ID}, s.now())
		return err
	})
}

func (s *Service) chosenImagesDisabled(ctx context.Context, q *store.Queries, measureID ids.MeasureID, storeID ids.StoreID, ref contentkind.ContentRef, extra []contentmatch.Sample) (int, bool, error) {
	content, err := q.MeasureContentImages(ctx, store.MeasureContentImagesParams{MeasureID: measureID, ContentKind: string(ref.Kind), ContentID: ref.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	chosen := len(content.ViolatingAssetIds)
	if err != nil || chosen == 0 {
		return chosen, false, err
	}
	snapshot := sanction.EvidenceRefOf(content.EvidenceOwnerKind, content.EvidenceSnapshotID)
	if snapshot == nil {
		return chosen, false, nil
	}
	own, err := s.d.ContentMatch.DisabledSamplesOfContent(ctx, measureID, ref)
	if err != nil {
		return chosen, false, err
	}
	samples := slices.Concat(own, extra)
	if len(samples) == 0 {
		return chosen, false, nil
	}
	prints, err := s.d.Content.SnapshotPrints(ctx, *snapshot, ref, storeID)
	if apperr.KindOf(err) == apperr.KindNotFound {
		s.d.Logger.WarnContext(ctx, "moderation.takedown_evidence_missing", "measure_id", measureID, "content_kind", ref.Kind, "content_id", ref.ID)
		return chosen, false, nil
	}
	if err != nil {
		return chosen, false, err
	}
	for _, assetID := range content.ViolatingAssetIds {
		covered := slices.ContainsFunc(prints, func(p contentaction.ImagePrint) bool {
			return p.AssetID == assetID && p.Detectable && slices.ContainsFunc(samples, func(sample contentmatch.Sample) bool {
				return contentmatch.SameImage(p.Fingerprint, sample.Fingerprint)
			})
		})
		if !covered {
			return chosen, false, nil
		}
	}
	return chosen, true, nil
}

func (s *Service) restsOnlyOnDisabledImages(ctx context.Context, q *store.Queries, measure store.ModerationMeasure, extra []contentmatch.Sample) (bool, error) {
	if measure.Status != string(sanction.MeasureStatusEnforced) || measure.Kind != string(sanction.MeasureContentTakedown) || measure.StoreID == nil {
		return false, nil
	}
	_, err := q.MatchReviewOfMeasure(ctx, measure.ID.UUID())
	if !errors.Is(err, pgx.ErrNoRows) {
		return false, err
	}
	contents, err := q.MeasureContentRefs(ctx, measure.ID)
	if err != nil {
		return false, err
	}
	found := false
	for _, c := range contents {
		ref := contentkind.ContentRef{Kind: contentkind.Kind(c.ContentKind), ID: c.ContentID}
		chosen, all, err := s.chosenImagesDisabled(ctx, q, measure.ID, *measure.StoreID, ref, extra)
		if err != nil || chosen > 0 && !all {
			return false, err
		}
		found = found || chosen > 0
	}
	return found, nil
}
