package reclaim

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/storage"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
)

const batchSize = 200

const SweepInterval = 5 * time.Minute

const ApplyInterval = 30 * time.Second

const GCLockTimeout = model.TransactionLockTimeout

var errUploadChanged = errors.New("media：暫存列已被別處轉走，這一輪不回收")

func isLockUnavailable(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "55P03"
}

type Deps struct {
	DB     *db.DB
	Store  storage.Store
	Now    func() time.Time
	Logger *slog.Logger
}

type Service struct{ d Deps }

func New(d Deps) *Service {
	if d.DB == nil || d.Store == nil || d.Now == nil {
		panic("media/reclaim：DB、Store 與 Now 是必要的")
	}
	required.Deps("reclaim.New", map[string]bool{"Logger": d.Logger == nil})
	return &Service{d: d}
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

type ApplyDeletionsArgs struct{}

func (ApplyDeletionsArgs) Kind() string { return "media.apply_deletions" }

const MaxAttempts = 10

func (ApplyDeletionsArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(ApplyInterval)
	o.MaxAttempts = MaxAttempts
	return o
}

func (s *Service) MarkDeleted(ctx context.Context, assetIDs []uuid.UUID) error {
	if err := model.RequireTx(ctx); err != nil {
		return err
	}
	ids := slices.Clone(assetIDs)
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	ids = slices.Compact(ids)
	if len(ids) == 0 {
		return nil
	}
	if _, err := s.q(ctx).RequestDeletions(ctx, store.RequestDeletionsParams{Ids: ids, Now: s.d.Now()}); err != nil {
		return fmt.Errorf("media：請求資產刪除：%w", err)
	}
	return nil
}

func (s *Service) ApplyDeletions(ctx context.Context) (int, error) {
	if err := model.RequireNoTx(ctx); err != nil {
		return 0, err
	}
	total := 0
	after := store.ListPendingDeletionRequestsParams{MaxRows: batchSize}
	for {
		rows, err := s.q(ctx).ListPendingDeletionRequests(ctx, after)
		if err != nil {
			return total, fmt.Errorf("media：列出待套用的刪除請求：%w", err)
		}
		for _, r := range rows {
			n, err := s.applyRequest(ctx, r.AssetID)
			if err != nil {
				return total, err
			}
			total += n
		}
		if len(rows) < batchSize {
			break
		}
		last := rows[len(rows)-1]
		after.AfterRequestedAt, after.AfterID = last.RequestedAt, last.AssetID
	}
	for {
		var n int64
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			var err error
			n, err = s.q(ctx).SettleConfirmedUploads(ctx, store.SettleConfirmedUploadsParams{Now: s.d.Now(), MaxRows: batchSize})
			return err
		})
		if err != nil {
			return total, fmt.Errorf("media：物化已確認的暫存：%w", err)
		}
		if n < batchSize {
			break
		}
	}
	return total, nil
}

func (s *Service) applyRequest(ctx context.Context, assetID uuid.UUID) (int, error) {
	applied := 0
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		now := s.d.Now()
		n, err := q.ApplyDeletionRequest(ctx, store.ApplyDeletionRequestParams{AssetID: assetID, Now: now})
		applied = int(n)
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("media：套用資產 %s 的刪除請求：%w", assetID, err)
	}
	return applied, nil
}

type Result struct {
	Claimed int

	Deleted int
}

func (s *Service) CollectGarbage(ctx context.Context) (Result, error) {
	if err := model.RequireNoTx(ctx); err != nil {
		return Result{}, err
	}
	var res Result
	if _, err := s.ApplyDeletions(ctx); err != nil {
		return res, err
	}
	afterExpires, afterID := time.Time{}, uuid.UUID{}
	for {
		now := s.d.Now()
		uploadedBefore := now.Add(-model.StuckUploadGrace)
		cands, err := s.q(ctx).ListReclaimableUploads(ctx, store.ListReclaimableUploadsParams{
			Now: now, UploadedBefore: uploadedBefore, AfterExpiresAt: afterExpires, AfterID: afterID, MaxRows: batchSize,
		})
		if err != nil {
			return res, fmt.Errorf("media：列出過期暫存：%w", err)
		}
		for _, c := range cands {
			won, err := s.reclaimUpload(ctx, c.ID, now, uploadedBefore)
			if err != nil {
				return res, err
			}
			if won {
				res.Claimed++
			}
		}
		if len(cands) < batchSize {
			break
		}
		last := cands[len(cands)-1]
		afterExpires, afterID = last.ExpiresAt, last.ID
	}
	deleted, err := s.DeleteAssets(ctx)
	res.Deleted = deleted
	return res, err
}

func (s *Service) reclaimUpload(ctx context.Context, id uuid.UUID, now, uploadedBefore time.Time) (bool, error) {
	won := false
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		won = false
		if _, err := s.d.DB.Conn(ctx).Exec(ctx, fmt.Sprintf("SET LOCAL lock_timeout = '%dms'", GCLockTimeout.Milliseconds())); err != nil {
			return fmt.Errorf("media：設定 GC 鎖逾時：%w", err)
		}
		q := s.q(ctx)
		if _, err := q.ReclaimUpload(ctx, store.ReclaimUploadParams{ID: id, Now: now, UploadedBefore: uploadedBefore}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		row, err := q.MarkReclaimedUploadDeleting(ctx, store.MarkReclaimedUploadDeletingParams{ID: id, Now: now})
		if errors.Is(err, pgx.ErrNoRows) {
			return errUploadChanged
		}
		if err != nil {
			return fmt.Errorf("media：暫存 %s 轉 DELETING：%w", id, err)
		}
		if row.AssetID != nil {
			if _, err := q.ClaimAssetsOfUploads(ctx, store.ClaimAssetsOfUploadsParams{Ids: []uuid.UUID{*row.AssetID}, Now: now}); err != nil {
				return fmt.Errorf("media：標記暫存的資產：%w", err)
			}
		}
		won = true
		return nil
	})
	if errors.Is(err, errUploadChanged) {
		return false, nil
	}
	if isLockUnavailable(err) {
		s.d.Logger.InfoContext(ctx, "media.gc_claim_conflict", "upload_id", id)
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("media：認領過期暫存 %s：%w", id, err)
	}
	return won, nil
}

func (s *Service) DeleteAssets(ctx context.Context) (int, error) {
	if err := model.RequireNoTx(ctx); err != nil {
		return 0, err
	}
	var errs []error
	total := 0
	after := uuid.UUID{}
	for {
		rows, err := s.q(ctx).ListDeletingUploads(ctx, store.ListDeletingUploadsParams{AfterID: after, MaxRows: batchSize})
		if err != nil {
			return total, errors.Join(append(errs, fmt.Errorf("media：列出刪除中的暫存：%w", err))...)
		}
		for _, r := range rows {
			deleted, err := s.deleteUpload(ctx, r)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			if deleted {
				total++
			}
		}
		if len(rows) < batchSize {
			break
		}
		after = rows[len(rows)-1].ID
	}
	after = uuid.UUID{}
	for {
		rows, err := s.q(ctx).ListDeletingAssets(ctx, store.ListDeletingAssetsParams{AfterID: after, MaxRows: batchSize})
		if err != nil {
			return total, errors.Join(append(errs, fmt.Errorf("media：列出刪除中的資產：%w", err))...)
		}
		for _, r := range rows {
			deleted, err := s.deleteAsset(ctx, r)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			if deleted {
				total++
			}
		}
		if len(rows) < batchSize {
			break
		}
		after = rows[len(rows)-1].ID
	}
	if err := s.deleteOrphanObjects(ctx); err != nil {
		errs = append(errs, err)
	}
	return total, errors.Join(errs...)
}

func (s *Service) deleteOrphanObjects(ctx context.Context) error {
	var errs []error
	after := ""
	for {
		keys, err := s.q(ctx).ListOrphanObjects(ctx, store.ListOrphanObjectsParams{AfterKey: after, MaxRows: batchSize})
		if err != nil {
			return errors.Join(append(errs, fmt.Errorf("media：列出待刪的遺留物件：%w", err))...)
		}
		for _, key := range keys {
			referenced, err := s.q(ctx).IsChunkObjectReferenced(ctx, key)
			if err != nil {
				errs = append(errs, fmt.Errorf("media：查遺留物件 %s 有沒有被引用：%w", key, err))
				continue
			}
			if !referenced {
				if err := s.d.Store.Delete(ctx, key); err != nil {
					errs = append(errs, fmt.Errorf("media：刪除遺留物件 %s：%w", key, err))
					continue
				}
			}
			if err := s.q(ctx).DeleteOrphanObject(ctx, key); err != nil {
				errs = append(errs, fmt.Errorf("media：移除遺留物件 %s 的記錄：%w", key, err))
			}
		}
		if len(keys) < batchSize {
			return errors.Join(errs...)
		}
		after = keys[len(keys)-1]
	}
}

func (s *Service) deleteSecureObjects(ctx context.Context, assetID uuid.UUID) error {
	chunks, err := s.q(ctx).ListSecureChunks(ctx, assetID)
	if err != nil {
		return fmt.Errorf("media：列出資產 %s 的段：%w", assetID, err)
	}
	listed, err := s.d.Store.List(ctx, storage.SecurePrefix(assetID))
	if err != nil {
		return fmt.Errorf("media：列出資產 %s 的物件：%w", assetID, err)
	}
	keys := slices.Clone(listed)
	for _, c := range chunks {
		keys = append(keys, c.ObjectKey)
	}
	slices.Sort(keys)
	keys = slices.Compact(keys)
	for _, k := range keys {
		if err := s.d.Store.Delete(ctx, k); err != nil {
			return fmt.Errorf("media：刪除資產 %s 的物件 %s：%w", assetID, k, err)
		}
	}
	return nil
}

func (s *Service) deleteUpload(ctx context.Context, r store.ListDeletingUploadsRow) (bool, error) {
	if r.PlannedAssetID != nil {
		if err := s.deleteSecureObjects(ctx, *r.PlannedAssetID); err != nil {
			return false, fmt.Errorf("media：刪除暫存 %s 的機敏物件：%w", r.ID, err)
		}
	}
	var keys []string
	if r.TmpKey != nil {
		keys = append(keys, *r.TmpKey)
	}
	if r.FinalKey != nil && r.PlannedAssetID == nil {
		keys = append(keys, *r.FinalKey)
	}
	for _, k := range keys {
		if err := s.d.Store.Delete(ctx, k); err != nil {
			return false, fmt.Errorf("media：刪除暫存 %s 的物件 %s：%w", r.ID, k, err)
		}
	}
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if _, err := s.q(ctx).MarkUploadDeleted(ctx, store.MarkUploadDeletedParams{ID: r.ID, Now: s.d.Now()}); err != nil {
			return fmt.Errorf("media：標記暫存已刪：%w", err)
		}
		if _, err := s.q(ctx).DeleteClaimOfUpload(ctx, r.ID); err != nil {
			return fmt.Errorf("media：刪除暫存 %s 的認領：%w", r.ID, err)
		}
		if r.PlannedAssetID != nil {
			if err := s.q(ctx).DeleteSecureChunks(ctx, *r.PlannedAssetID); err != nil {
				return fmt.Errorf("media：刪除暫存 %s 的段記錄：%w", r.ID, err)
			}
		}
		return nil
	})
	return err == nil, err
}

func (s *Service) deleteAsset(ctx context.Context, r store.ListDeletingAssetsRow) (bool, error) {
	if model.Visibility(r.Visibility) == model.VisibilitySecure {
		if err := s.deleteSecureObjects(ctx, r.ID); err != nil {
			return false, err
		}
	} else if err := s.d.Store.Delete(ctx, r.ObjectKey); err != nil {
		return false, fmt.Errorf("media：刪除資產 %s 的物件：%w", r.ID, err)
	}
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		if _, err := q.SettleDeletedAssetUploads(ctx, store.SettleDeletedAssetUploadsParams{AssetID: r.ID, Now: s.d.Now()}); err != nil {
			return fmt.Errorf("media：轉換資產 %s 的暫存列：%w", r.ID, err)
		}
		if _, err := q.DeleteClaimsOfAsset(ctx, r.ID); err != nil {
			return fmt.Errorf("media：刪除資產 %s 的認領：%w", r.ID, err)
		}
		if _, err := q.DeleteRequestOfAsset(ctx, r.ID); err != nil {
			return fmt.Errorf("media：刪除資產 %s 的刪除請求：%w", r.ID, err)
		}
		if _, err := s.q(ctx).MarkAssetDeleted(ctx, store.MarkAssetDeletedParams{ID: r.ID, Now: s.d.Now()}); err != nil {
			return fmt.Errorf("media：標記資產已刪：%w", err)
		}
		if model.Visibility(r.Visibility) == model.VisibilitySecure {
			if err := s.q(ctx).DeleteSecureChunks(ctx, r.ID); err != nil {
				return fmt.Errorf("media：刪除資產 %s 的段記錄：%w", r.ID, err)
			}
		}
		return nil
	})
	return err == nil, err
}

type deleteWorker struct {
	river.WorkerDefaults[ApplyDeletionsArgs]
	svc *Service
}

func (w *deleteWorker) Work(ctx context.Context, _ *river.Job[ApplyDeletionsArgs]) error {
	if _, err := w.svc.ApplyDeletions(ctx); err != nil {
		return err
	}
	_, err := w.svc.DeleteAssets(ctx)
	return err
}

func (w *deleteWorker) Timeout(*river.Job[ApplyDeletionsArgs]) time.Duration { return 5 * time.Minute }

type GCArgs struct{}

func (GCArgs) Kind() string { return "media.gc_uploads" }

func (GCArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(SweepInterval)
	o.MaxAttempts = MaxAttempts
	return o
}

type gcWorker struct {
	river.WorkerDefaults[GCArgs]
	svc *Service
}

func (w *gcWorker) Work(ctx context.Context, _ *river.Job[GCArgs]) error {
	_, err := w.svc.CollectGarbage(ctx)
	return err
}

func (w *gcWorker) Timeout(*river.Job[GCArgs]) time.Duration { return 5 * time.Minute }

func AddWorkers(workers *river.Workers, s *Service) {
	river.AddWorker(workers, &deleteWorker{svc: s})
	river.AddWorker(workers, &gcWorker{svc: s})
}

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(ApplyInterval),
			func() (river.JobArgs, *river.InsertOpts) { return ApplyDeletionsArgs{}, nil },
			&river.PeriodicJobOpts{ID: "media.apply_deletions", RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(SweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return GCArgs{}, nil },
			&river.PeriodicJobOpts{ID: "media.gc_uploads", RunOnStart: true},
		),
	}
}
