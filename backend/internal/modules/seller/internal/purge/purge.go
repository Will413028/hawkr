package purge

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/revalidate"
)

const batchSize int32 = 100

type Deps struct {
	DB     *db.DB
	Events *events.Bus
	Jobs   jobs.Enqueuer

	Media model.Media

	Payment      Payment
	Parties      retention.PartyAccounts
	Now          func() time.Time
	Preservation *preservation.Module
}

type Payment interface {
	ForgetOwners(ctx context.Context, storeIDs []ids.StoreID) error
}

type Service struct {
	d     Deps
	pres  *preservation.Module
	gate  retention.Gate
	hooks hooks
}

func New(d Deps) *Service {
	pres := d.Preservation
	return &Service{d: d, pres: pres, gate: retention.NewGate(pres, d.Parties)}
}

func (s *Service) Run(ctx context.Context) (int, error) {
	purged := 0
	for i, stage := range []func(context.Context, *ids.StoreID) (int, int, *ids.StoreID, error){s.retireBatch, s.purgeBatch, s.expireIdentityHashBatch} {
		var after *ids.StoreID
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

type storeOwner struct {
	storeID   ids.StoreID
	accountID ids.AccountID
}

var storeHolds = retention.Policy[storeOwner]{
	Job:      "seller.purge_pii",
	Stores:   func(o storeOwner) []ids.StoreID { return retention.Self(o.storeID) },
	Accounts: func(o storeOwner) []ids.AccountID { return retention.Self(o.accountID) },
}

func (s *Service) holds(ctx context.Context, stores []storeOwner) (map[ids.StoreID]bool, error) {
	_, held, err := storeHolds.Split(ctx, s.gate, stores)
	if err != nil {
		return nil, err
	}
	out := make(map[ids.StoreID]bool, len(held))
	for _, o := range held {
		out[o.storeID] = true
	}
	return out, nil
}

func (s *Service) retireBatch(ctx context.Context, after *ids.StoreID) (int, int, *ids.StoreID, error) {
	var due []ids.StoreID
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		rows, err := store.New(s.d.DB.Conn(ctx)).RetireDueStores(ctx, store.RetireDueStoresParams{
			Now: s.d.Now().UTC(), Hours: model.StoreRetireAfterHours, BatchLimit: batchSize, AfterStoreID: ids.UUIDPtr(after),
		})
		if err != nil {
			return err
		}
		due = make([]ids.StoreID, len(rows))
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

func (s *Service) retireStore(ctx context.Context, storeID ids.StoreID) (bool, error) {
	done := false
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		done = false
		q := store.New(s.d.DB.Conn(ctx))
		now := s.d.Now().UTC()
		params := store.RetireDueStoresParams{Now: now, Hours: model.StoreRetireAfterHours, BatchLimit: 1, StoreIds: ids.UUIDs([]ids.StoreID{storeID})}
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
		retired, err := q.RetireStores(ctx, store.RetireStoresParams{StoreIds: ids.UUIDs([]ids.StoreID{storeID}), Now: &now})
		if err != nil || len(retired) == 0 {
			return err
		}
		done = true
		if err := s.d.Jobs.Enqueue(ctx, revalidate.Args{Tags: revalidate.StoreTags(row.StoreID, row.StoreCode)}, nil); err != nil {
			return err
		}
		var released []ids.AssetID
		for _, asset := range []*ids.AssetID{row.LogoAssetID, row.CoverAssetID} {
			if asset != nil {
				released = append(released, *asset)
			}
		}
		if len(released) > 0 {
			if err := s.d.Media.MarkDeleted(ctx, released); err != nil {
				return err
			}
		}
		return events.PublishRequired(ctx, s.d.Events, model.StoreRetired{
			EventID: uuid.NewV7(), OccurredAt: now, StoreID: row.StoreID, StoreCode: row.StoreCode, AccountID: row.AccountID,
		}, model.StoreRetiredMeasureSubscriber)
	})
	return done, err
}

func (s *Service) purgeBatch(ctx context.Context, after *ids.StoreID) (int, int, *ids.StoreID, error) {
	purgedCount, candidateCount := 0, 0
	var last *ids.StoreID
	s.hooks.beforePurgeBatch()
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		purgedCount, candidateCount, last = 0, 0, nil
		q := store.New(s.d.DB.Conn(ctx))
		now := s.d.Now().UTC()
		params := store.RetireDueStoresParams{
			SecondStage: true, Now: now, Hours: retention.Hours(retention.StoreClosure), BatchLimit: batchSize, AfterStoreID: ids.UUIDPtr(after),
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
		due := make([]ids.StoreID, len(rows))
		for i, r := range rows {
			due[i] = r.StoreID
		}
		params.StoreIds, params.AfterStoreID = ids.UUIDs(due), nil
		rechecked, err := q.RetireDueStores(ctx, params)
		if err != nil {
			return err
		}
		recheck := make([]ids.StoreID, len(rechecked))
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
		var candidates []ids.StoreID
		for _, id := range recheck {
			if !held[id] {
				candidates = append(candidates, id)
			}
		}
		if len(candidates) == 0 {
			return nil
		}
		cleared, err := q.PurgeStores(ctx, store.PurgeStoresParams{StoreIds: ids.UUIDs(candidates), Now: &now})
		if err != nil {
			return err
		}
		purgedCount = len(cleared)
		purged := make([]ids.StoreID, len(cleared))
		for i, r := range cleared {
			purged[i] = r.StoreID
			if err := s.d.Jobs.Enqueue(ctx, revalidate.Args{Tags: revalidate.StoreTags(r.StoreID, r.StoreCode)}, nil); err != nil {
				return err
			}
		}
		applications, err := q.PurgeKYCApplications(ctx, store.PurgeKYCApplicationsParams{StoreIds: ids.UUIDs(purged), Now: &now})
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
		retired := make([]ids.AssetID, 0, len(deleted))
		for _, d := range deleted {
			retired = append(retired, d.AssetID)
		}
		if len(retired) > 0 {
			if err := s.d.Media.MarkDeleted(ctx, retired); err != nil {
				return err
			}
		}
		if _, err := q.PurgeAgreementSources(ctx, store.PurgeAgreementSourcesParams{StoreIds: ids.UUIDs(purged), Now: &now}); err != nil {
			return err
		}
		return s.d.Payment.ForgetOwners(ctx, purged)
	})
	return purgedCount, candidateCount, last, err
}

func (s *Service) expireIdentityHashBatch(ctx context.Context, after *ids.StoreID) (int, int, *ids.StoreID, error) {
	var deleted, candidates int
	var last *ids.StoreID
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		deleted, candidates, last = 0, 0, nil
		q := store.New(s.d.DB.Conn(ctx))
		now := s.d.Now().UTC()
		rows, err := q.ExpiredIdentityHashStores(ctx, store.ExpiredIdentityHashStoresParams{
			Now: now, Hours: retention.Hours(retention.IdentityHash), AfterStoreID: ids.UUIDPtr(after), BatchLimit: batchSize,
		})
		if err != nil {
			return err
		}
		candidates = len(rows)
		if candidates == 0 {
			return nil
		}
		matched := make([]ids.StoreID, len(rows))
		owners := make([]storeOwner, len(rows))
		for i, row := range rows {
			matched[i], owners[i] = row.StoreID, storeOwner{row.StoreID, row.AccountID}
		}
		last = &matched[candidates-1]
		s.hooks.afterHashCandidates()
		held, err := s.holds(ctx, owners)
		if err != nil {
			return err
		}
		var due []ids.StoreID
		for _, id := range matched {
			if !held[id] {
				due = append(due, id)
			}
		}
		if len(due) == 0 {
			return nil
		}
		if _, err := q.DeleteExpiredAccountIdentityHashes(ctx, store.DeleteExpiredAccountIdentityHashesParams{StoreIds: ids.UUIDs(due), Now: now, Hours: retention.Hours(retention.IdentityHash)}); err != nil {
			return err
		}
		deleted = len(due)
		return nil
	})
	return deleted, candidates, last, err
}
