package purge

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/revalidate"
)

const batchSize int32 = 100

type Deps struct {
	DB     *db.DB
	Events *events.Bus
	Jobs   jobs.Enqueuer

	Media model.Media

	Payment Payment
	Now     func() time.Time
}

type Payment interface {
	ForgetOwners(ctx context.Context, storeIDs []int64) error
}

type Service struct {
	d     Deps
	pres  *preservation.Registry
	hooks hooks
}

func New(d Deps) *Service { return &Service{d: d, pres: preservation.New(d.DB, d.Now)} }

func (s *Service) Run(ctx context.Context) (int, error) {
	purged := 0
	for i, stage := range []func(context.Context, *int64) (int, int, *int64, error){s.retireBatch, s.purgeBatch, s.expireIdentityHashBatch} {
		var after *int64
		for {
			done, candidates, last, err := stage(ctx, after)
			if i == 1 {
				purged += done
			}
			if err != nil {
				return purged, err
			}
			if candidates < int(batchSize) {
				break
			}
			after = last
		}
	}
	return purged, nil
}

type storeOwner struct{ storeID, accountID int64 }

func (s *Service) holds(ctx context.Context, stores []storeOwner, now time.Time) (map[int64]bool, error) {
	storeIDs := make([]int64, len(stores))
	accountIDs := make([]int64, len(stores))
	for i, st := range stores {
		storeIDs[i], accountIDs[i] = st.storeID, st.accountID
	}
	byStore, err := s.pres.HeldSubjects(ctx, preservation.SubjectStore, storeIDs, now)
	if err != nil {
		return nil, err
	}
	byAccount, err := s.pres.HeldSubjects(ctx, preservation.SubjectAccount, accountIDs, now)
	if err != nil {
		return nil, err
	}
	held := make(map[int64]bool, len(stores))
	for _, st := range stores {
		held[st.storeID] = byStore[st.storeID] || byAccount[st.accountID]
	}
	return held, nil
}

func (s *Service) retireBatch(ctx context.Context, after *int64) (int, int, *int64, error) {
	retiredCount, candidateCount := 0, 0
	var last *int64
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		retiredCount, candidateCount, last = 0, 0, nil
		q := store.New(s.d.DB.Conn(ctx))
		now := s.d.Now().UTC()
		params := store.RetireDueStoresParams{
			Now: now, Hours: model.StoreRetireAfterHours, BatchLimit: batchSize, AfterStoreID: after,
		}
		due, err := q.RetireDueStores(ctx, params)
		if err != nil {
			return err
		}
		if len(due) == 0 {
			return nil
		}
		candidateCount = len(due)
		lastID := due[len(due)-1].StoreID
		last = &lastID
		s.hooks.afterCandidates()
		candidates := make([]int64, len(due))
		for i, row := range due {
			candidates[i] = row.StoreID
		}
		params.StoreIds, params.AfterStoreID = candidates, nil
		if due, err = q.RetireDueStores(ctx, params); err != nil {
			return err
		}
		owners := make([]storeOwner, len(due))
		for i, row := range due {
			owners[i] = storeOwner{row.StoreID, row.AccountID}
		}
		held, err := s.holds(ctx, owners, now)
		if err != nil {
			return err
		}
		candidates = candidates[:0]
		byID := make(map[int64]store.RetireDueStoresRow, len(due))
		for _, row := range due {
			if held[row.StoreID] {
				continue
			}
			candidates = append(candidates, row.StoreID)
			byID[row.StoreID] = row
		}
		if len(candidates) == 0 {
			return nil
		}
		retired, err := q.RetireStores(ctx, store.RetireStoresParams{StoreIds: candidates, Now: &now})
		if err != nil {
			return err
		}
		retiredCount = len(retired)
		voidedReviews, err := q.VoidOpenMatchReviewsByStores(ctx, store.VoidOpenMatchReviewsByStoresParams{StoreIds: retired, Now: &now})
		if err != nil {
			return err
		}
		type reviewHold struct {
			owner  preservation.Owner
			holder preservation.Holder
		}
		var reviewHolds []reviewHold
		for _, review := range voidedReviews {
			if err := events.Publish(ctx, s.d.Events, model.MatchReviewClosed{
				EventID: uuid.NewV7(), OccurredAt: now, ReviewID: review.ID, StoreID: review.StoreID, AccountID: review.AccountID,
				Content: model.ContentRef{Kind: contentkind.Kind(review.ContentKind), ID: review.ContentID},
				Status:  model.MatchReviewVoided, MeasureID: review.MeasureID, EvidenceRef: model.EvidenceRefOf(review.EvidenceOwnerKind, review.EvidenceSnapshotID),
			}); err != nil {
				return err
			}
			if review.MeasureID == nil && review.EvidenceOwnerKind != nil {
				owner, ok := preservationOwner(model.EvidenceOwnerKind(*review.EvidenceOwnerKind))
				if !ok {
					return errors.New("seller/purge: unknown match review evidence owner")
				}
				reviewHolds = append(reviewHolds, reviewHold{owner: owner, holder: preservation.Holder{Kind: preservation.HolderMatchReview, ID: review.ID}})
			}
		}
		type measureHold struct {
			measureID uuid.UUID
			owner     preservation.Owner
			until     time.Time
		}
		var measureHolds []measureHold
		seenHolds := make(map[struct {
			measureID uuid.UUID
			owner     preservation.Owner
		}]struct{})
		retiredIDs := make([]int64, len(retired))
		copy(retiredIDs, retired)
		refs, err := q.LockActiveMeasureEvidenceRefsByStore(ctx, retiredIDs)
		if err != nil {
			return err
		}
		until := now.Add(retention.Period(retention.StoreClosure))
		for _, ref := range refs {
			owner, ok := preservationOwner(model.EvidenceOwnerKind(*ref.EvidenceOwnerKind))
			if !ok {
				return errors.New("seller/purge: unknown evidence owner")
			}
			key := struct {
				measureID uuid.UUID
				owner     preservation.Owner
			}{ref.MeasureID, owner}
			if _, ok := seenHolds[key]; ok {
				continue
			}
			seenHolds[key] = struct{}{}
			measureHolds = append(measureHolds, measureHold{measureID: ref.MeasureID, owner: owner, until: until})
		}
		for _, id := range retired {
			row := byID[id]
			if err := s.d.Jobs.Enqueue(ctx, revalidate.Args{Tags: revalidate.StoreTags(row.StoreID, row.StoreCode)}, nil); err != nil {
				return err
			}
			var released []uuid.UUID
			for _, asset := range []*uuid.UUID{row.LogoAssetID, row.CoverAssetID} {
				if asset != nil {
					released = append(released, *asset)
				}
			}
			if len(released) > 0 {
				if err := s.d.Media.MarkDeleted(ctx, released); err != nil {
					return err
				}
			}
			if err := events.Publish(ctx, s.d.Events, model.StoreRetired{
				EventID: uuid.NewV7(), OccurredAt: now, StoreID: row.StoreID, StoreCode: row.StoreCode, AccountID: row.AccountID,
			}); err != nil {
				return err
			}
		}
		for _, hold := range measureHolds {
			if err := s.pres.SetUntil(ctx, hold.owner, preservation.Holder{Kind: preservation.HolderMeasure, ID: hold.measureID}, hold.until); err != nil {
				return err
			}
		}
		for _, hold := range reviewHolds {
			if err := s.pres.Release(ctx, hold.owner, hold.holder); err != nil {
				return err
			}
		}
		return nil
	})
	return retiredCount, candidateCount, last, err
}

func preservationOwner(owner model.EvidenceOwnerKind) (preservation.Owner, bool) {
	switch owner {
	case model.EvidenceOwnerSocial:
		return preservation.OwnerSocial, true
	case model.EvidenceOwnerIM:
		return preservation.OwnerIM, true
	case model.EvidenceOwnerReview:
		return preservation.OwnerReview, true
	case model.EvidenceOwnerCatalog:
		return preservation.OwnerCatalog, true
	default:
		return "", false
	}
}

func (s *Service) purgeBatch(ctx context.Context, after *int64) (int, int, *int64, error) {
	purgedCount, candidateCount := 0, 0
	var last *int64
	s.hooks.beforePurgeBatch()
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		purgedCount, candidateCount, last = 0, 0, nil
		q := store.New(s.d.DB.Conn(ctx))
		now := s.d.Now().UTC()
		params := store.RetireDueStoresParams{
			SecondStage: true, Now: now, Hours: retention.Hours(retention.StoreClosure), BatchLimit: batchSize, AfterStoreID: after,
		}
		rows, err := q.RetireDueStores(ctx, params)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		candidateCount = len(rows)
		lastID := rows[len(rows)-1].StoreID
		last = &lastID
		s.hooks.afterPurgeCandidates()
		due := make([]int64, len(rows))
		for i, r := range rows {
			due[i] = r.StoreID
		}
		params.StoreIds, params.AfterStoreID = due, nil
		rechecked, err := q.RetireDueStores(ctx, params)
		if err != nil {
			return err
		}
		recheck := make([]int64, len(rechecked))
		for i, r := range rechecked {
			recheck[i] = r.StoreID
		}
		owners := make([]storeOwner, len(rechecked))
		for i, r := range rechecked {
			owners[i] = storeOwner{r.StoreID, r.AccountID}
		}
		held, err := s.holds(ctx, owners, now)
		if err != nil {
			return err
		}
		var candidates []int64
		for _, id := range recheck {
			if !held[id] {
				candidates = append(candidates, id)
			}
		}
		if len(candidates) == 0 {
			return nil
		}
		cleared, err := q.PurgeStores(ctx, store.PurgeStoresParams{StoreIds: candidates, Now: &now})
		if err != nil {
			return err
		}
		purgedCount = len(cleared)
		purged := make([]int64, len(cleared))
		for i, r := range cleared {
			purged[i] = r.StoreID
			if err := s.d.Jobs.Enqueue(ctx, revalidate.Args{Tags: revalidate.StoreTags(r.StoreID, r.StoreCode)}, nil); err != nil {
				return err
			}
		}
		applications, err := q.PurgeKYCApplications(ctx, store.PurgeKYCApplicationsParams{StoreIds: purged, Now: &now})
		if err != nil {
			return err
		}
		if _, err := q.PurgeKYCRegistrationChecks(ctx, applications); err != nil {
			return err
		}
		deleted, err := q.PurgeKYCDocuments(ctx, applications)
		if err != nil {
			return err
		}
		retired := make([]uuid.UUID, 0, len(deleted))
		for _, d := range deleted {
			retired = append(retired, d.AssetID)
		}
		if len(retired) > 0 {
			if err := s.d.Media.MarkDeleted(ctx, retired); err != nil {
				return err
			}
		}
		if _, err := q.PurgeAgreementSources(ctx, store.PurgeAgreementSourcesParams{StoreIds: purged, Now: &now}); err != nil {
			return err
		}
		return s.d.Payment.ForgetOwners(ctx, purged)
	})
	return purgedCount, candidateCount, last, err
}

func (s *Service) expireIdentityHashBatch(ctx context.Context, after *int64) (int, int, *int64, error) {
	var deleted, candidates int
	var last *int64
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		deleted, candidates, last = 0, 0, nil
		q := store.New(s.d.DB.Conn(ctx))
		now := s.d.Now().UTC()
		rows, err := q.ExpiredIdentityHashStores(ctx, store.ExpiredIdentityHashStoresParams{
			Now: now, Hours: retention.Hours(retention.IdentityHash), AfterStoreID: after, BatchLimit: batchSize,
		})
		if err != nil {
			return err
		}
		candidates = len(rows)
		if candidates == 0 {
			return nil
		}
		ids := make([]int64, len(rows))
		owners := make([]storeOwner, len(rows))
		for i, row := range rows {
			ids[i], owners[i] = row.StoreID, storeOwner{row.StoreID, row.AccountID}
		}
		last = &ids[candidates-1]
		s.hooks.afterHashCandidates()
		held, err := s.holds(ctx, owners, now)
		if err != nil {
			return err
		}
		var due []int64
		for _, id := range ids {
			if !held[id] {
				due = append(due, id)
			}
		}
		if len(due) == 0 {
			return nil
		}
		if _, err := q.DeleteExpiredAccountIdentityHashes(ctx, store.DeleteExpiredAccountIdentityHashesParams{StoreIds: due, Now: now, Hours: retention.Hours(retention.IdentityHash)}); err != nil {
			return err
		}
		deleted = len(due)
		return nil
	})
	return deleted, candidates, last, err
}
