package purge

import (
	"context"
	"errors"
	"slices"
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
	Parties preservation.PartyAccounts
	Now     func() time.Time
}

type Payment interface {
	ForgetOwners(ctx context.Context, storeIDs []int64) error
}

type Service struct {
	d     Deps
	pres  *preservation.Registry
	gate  preservation.Gate
	hooks hooks
}

func New(d Deps) *Service {
	pres := preservation.New(d.DB, d.Now)
	return &Service{d: d, pres: pres, gate: preservation.NewGate(pres, d.Parties)}
}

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

var storeHolds = preservation.Policy[storeOwner]{
	Job:      "seller.purge_pii",
	Stores:   func(o storeOwner) []int64 { return preservation.Self(o.storeID) },
	Accounts: func(o storeOwner) []int64 { return preservation.Self(o.accountID) },
}

func (s *Service) holds(ctx context.Context, stores []storeOwner) (map[int64]bool, error) {
	_, held, err := storeHolds.Split(ctx, s.gate, stores)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]bool, len(held))
	for _, o := range held {
		out[o.storeID] = true
	}
	return out, nil
}

func (s *Service) retireBatch(ctx context.Context, after *int64) (int, int, *int64, error) {
	var due []int64
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		rows, err := store.New(s.d.DB.Conn(ctx)).RetireDueStores(ctx, store.RetireDueStoresParams{
			Now: s.d.Now().UTC(), Hours: model.StoreRetireAfterHours, BatchLimit: batchSize, AfterStoreID: after,
		})
		if err != nil {
			return err
		}
		due = make([]int64, len(rows))
		for i, row := range rows {
			due[i] = row.StoreID
		}
		return nil
	})
	if err != nil || len(due) == 0 {
		return 0, 0, nil, err
	}
	last := due[len(due)-1]
	retiredCount := 0
	for _, storeID := range due {
		retired, err := s.retireStore(ctx, storeID)
		if err != nil {
			return retiredCount, len(due), &last, err
		}
		if retired {
			retiredCount++
		}
	}
	return retiredCount, len(due), &last, nil
}

func (s *Service) retireStore(ctx context.Context, storeID int64) (bool, error) {
	done := false
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		done = false
		q := store.New(s.d.DB.Conn(ctx))
		now := s.d.Now().UTC()
		params := store.RetireDueStoresParams{Now: now, Hours: model.StoreRetireAfterHours, BatchLimit: 1, StoreIds: []int64{storeID}}
		rows, err := q.RetireDueStores(ctx, params)
		if err != nil || len(rows) == 0 {
			return err
		}
		s.hooks.afterCandidates()
		if rows, err = q.RetireDueStores(ctx, params); err != nil || len(rows) == 0 {
			return err
		}
		row := rows[0]
		held, err := s.holds(ctx, []storeOwner{{row.StoreID, row.AccountID}})
		if err != nil || held[row.StoreID] {
			return err
		}
		retired, err := q.RetireStores(ctx, store.RetireStoresParams{StoreIds: []int64{storeID}, Now: &now})
		if err != nil || len(retired) == 0 {
			return err
		}
		done = true
		voidedReviews, err := q.VoidOpenMatchReviewsByStores(ctx, store.VoidOpenMatchReviewsByStoresParams{StoreIds: retired, Now: &now})
		if err != nil {
			return err
		}
		type reviewHold struct {
			owner  preservation.Owner
			holder preservation.Holder
		}
		var reviewHolds []reviewHold
		slices.SortFunc(voidedReviews, func(a, b store.SellerMatchReview) int {
			return model.CompareContentNotice(
				model.ContentRef{Kind: contentkind.Kind(a.ContentKind), ID: a.ContentID},
				model.ContentRef{Kind: contentkind.Kind(b.ContentKind), ID: b.ContentID})
		})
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
		refs, err := q.LockActiveMeasureEvidenceRefsByStore(ctx, retired)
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
	return done, err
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
		held, err := s.holds(ctx, owners)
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
		held, err := s.holds(ctx, owners)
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
