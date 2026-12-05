// Package review 是 review 模組的公開 API：訂單項目的買家評價、店家回覆、隱藏與還原、評價統計。
//
// 職責、擁有的資料與不變量見同目錄的 AGENTS.md。
package review

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"slices"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/evidence"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/purge"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/rating"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/read"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/write"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

//go:embed db/migrations/*.sql db/migrations/atlas.sum
var migrationFiles embed.FS

// Migrations 回傳本模組的 migration，給 internal/app 登記。
func Migrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "db/migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

// Orders 是 review 對訂單的唯一依賴；訂單不存在回 ErrOrderNotFound，其他錯誤是暫時性故障。
type Orders = model.Orders

// Buyers 是提交時查上傳者帳號的 buyer 公開 API；正式組裝傳 *buyer.Module。
type Buyers = write.Buyers

// Stores 是讀店家（取 store_code）的 seller 公開 API；正式組裝傳 *seller.Module。
type Stores = write.Stores

// Catalog 是評分 worker 寫商品評分的 catalog 公開 API；正式組裝傳 *catalog.Module。
type Catalog = model.Catalog

// ErrOrderNotFound 是 Orders 的實作回報「訂單不存在」的方式。
var ErrOrderNotFound = model.ErrOrderNotFound

// Deps 是模組需要的外部依賴，全部在組裝點提供。
type Deps struct {
	DB     *db.DB
	Events *events.Bus
	// Media 是 media 模組（*media.Module）：附圖在寫入的 transaction 內 Confirm，刪帳清除的評價的附圖 MarkDeleted。
	Media   model.Media
	Jobs    jobs.Enqueuer
	Buyers  Buyers
	Stores  Stores
	Orders  Orders
	Catalog Catalog
	// NewID 產生實體的主鍵與事件 ID，組裝點給 uuid.NewV7（ADR 2026-09-25-row-identity-by-data-kind）。
	NewID func() uuid.UUID
	// Now 是目前時間；測試注入固定值。
	Now    func() time.Time
	Logger *slog.Logger
}

type (
	Review         = model.Review
	RelayReview    = model.RelayReview
	ReviewStore    = model.ReviewStore
	ReportedReview = model.ReportedReview
	Image          = model.Image
	Reply          = model.Reply
	Cursor         = model.Cursor
	Page           = model.Page
	Filter         = model.Filter
	SubmitInput    = model.SubmitInput
	ReplyInput     = model.ReplyInput
	HideInput      = model.HideInput
	RestoreInput   = model.RestoreInput
	Hide           = model.Hide
	// TakedownContentError 是內容下架的對象不成立；OnMeasureCreated 回這個錯誤讓措施回滾。
	TakedownContentError = write.TakedownContentError
	EvidenceSnapshot     = evidence.Snapshot
	EvidenceExcerpt      = evidence.Excerpt
	EvidenceContent      = evidence.Content
	EvidenceImage        = evidence.Image
	EvidenceRef          = evidence.Ref
	EvidenceFreezeInput  = evidence.FreezeInput
	ProductStats         = model.ProductStats
	StoreStats           = model.StoreStats
	StoreRating          = model.StoreRating
	OrderForReview       = model.OrderForReview
	OrderItem            = model.OrderItem
	Reason               = model.Reason
	ReviewCreated        = model.ReviewCreated
	ReviewHidden         = model.ReviewHidden
	ReviewRestored       = model.ReviewRestored
)

const (
	MaxContentRunes          = model.MaxContentRunes
	MaxImages                = model.MaxImages
	MaxPageSize              = model.MaxPageSize
	MaxStoreRatingStatsBatch = model.MaxStoreRatingStatsBatch
	OrderStatusCompleted     = model.OrderStatusCompleted

	ReasonAlreadyExists      = model.ReasonAlreadyExists
	ReasonOrderNotFound      = model.ReasonOrderNotFound
	ReasonOrderNotReviewable = model.ReasonOrderNotReviewable
	ReasonItemHasNoProduct   = model.ReasonItemHasNoProduct
	ReasonWindowExpired      = model.ReasonWindowExpired
	ReasonNotReplyable       = model.ReasonNotReplyable
	ReasonModerationRejected = model.ReasonModerationRejected
)

// ReasonOf 回傳 err 帶的 review 業務原因；沒有時是空字串。
func ReasonOf(err error) Reason { return model.ReasonOf(err) }

// Module 是 review 模組。
type Module struct {
	write    *write.Service
	read     *read.Service
	purge    *purge.Service
	rating   *rating.Service
	evidence *evidence.Service
}

// New 建立模組。
func New(d Deps) *Module {
	if d.Now == nil || d.NewID == nil {
		panic("review: Now 與 NewID 是必要的")
	}
	if d.Orders == nil || d.Buyers == nil || d.Stores == nil || d.Catalog == nil {
		panic("review: Orders、Buyers、Stores 與 Catalog 是必要的")
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Module{
		evidence: evidence.New(d.DB, d.Media, d.Now, d.NewID),
		write: write.New(write.Deps{
			DB: d.DB, Events: d.Events, Media: d.Media, Jobs: d.Jobs, Buyers: d.Buyers, Stores: d.Stores, Orders: d.Orders,
			NewID: d.NewID, Now: d.Now, Logger: d.Logger,
		}),
		read:   read.New(read.Deps{DB: d.DB}),
		rating: rating.New(rating.Deps{DB: d.DB, Jobs: d.Jobs, Catalog: d.Catalog, Stores: d.Stores, NewID: d.NewID, Now: d.Now, Logger: d.Logger}),
		purge: purge.New(purge.Deps{
			DB: d.DB, Jobs: d.Jobs, Media: d.Media, Stores: d.Stores, NewID: d.NewID, Now: d.Now, Logger: d.Logger,
		}),
	}
}

// Submit 提交一則評價：訂單要已完成、屬於買家、在期限內；product_id、sku_name、price、商品圖都取自訂單項目。
func (m *Module) Submit(ctx context.Context, in SubmitInput) (Review, error) {
	return m.write.Submit(ctx, in)
}

// Reply 是店家回覆評價（可覆蓋）；店家要有 CapMarketing。
func (m *Module) Reply(ctx context.Context, in ReplyInput) (Review, error) {
	return m.write.Reply(ctx, in)
}

// Hide 隱藏一則評價（moderation 呼叫），冪等；新隱藏時同 transaction 登記商品評分待重算。
func (m *Module) Hide(ctx context.Context, in HideInput) (Hide, error) { return m.write.Hide(ctx, in) }

// Restore 還原目前未還原的隱藏，同 transaction 登記商品評分待重算。
func (m *Module) Restore(ctx context.Context, in RestoreInput) (Hide, error) {
	return m.write.Restore(ctx, in)
}

// ListProductReviews 是商品的公開評價；viewerBuyerID 大於 0 時套用觀看者的封鎖。size 為 0 用預設，超過 MaxPageSize 以上限計。
func (m *Module) ListProductReviews(ctx context.Context, productID uuid.UUID, viewerBuyerID int64, f Filter, after *Cursor, size int32) (Page, error) {
	return m.read.ListProductReviews(ctx, productID, viewerBuyerID, f, after, size)
}

// ListStoreReviews 是店家的公開評價，規則同 ListProductReviews。
func (m *Module) ListStoreReviews(ctx context.Context, storeID, viewerBuyerID int64, f Filter, after *Cursor, size int32) (Page, error) {
	return m.read.ListStoreReviews(ctx, storeID, viewerBuyerID, f, after, size)
}

// ListOwnStoreReviews 是店家自己後台的評價：公開可讀，不套觀看者。
func (m *Module) ListOwnStoreReviews(ctx context.Context, storeID int64, f Filter, after *Cursor, size int32) (Page, error) {
	return m.read.ListOwnStoreReviews(ctx, storeID, f, after, size)
}

// ListMyReviews 是作者本人的評價歷史（隱藏的不給作者）；orderItemID 大於 0 時只列那個訂單項目的評價。
func (m *Module) ListMyReviews(ctx context.Context, buyerID, orderItemID int64, after *Cursor, size int32) (Page, error) {
	return m.read.ListMyReviews(ctx, buyerID, orderItemID, after, size)
}

// GetReview 是單筆公開讀取：不可讀的與不存在的同為 NotFound。
func (m *Module) GetReview(ctx context.Context, id uuid.UUID, viewerBuyerID int64) (Review, error) {
	return m.read.GetReview(ctx, id, viewerBuyerID)
}

// ReviewForReport 是檢舉用的評價證據讀取（moderation 凍結快照用，不是顯示用）：可讀規則同 GetReview（公開可讀述詞與觀看者封鎖），不可讀與不存在同為 NotFound；
// 不鎖列、不開 transaction，加入呼叫方的。
func (m *Module) ReviewForReport(ctx context.Context, id uuid.UUID, viewerBuyerID int64) (ReportedReview, error) {
	return m.read.ReviewForReport(ctx, id, viewerBuyerID)
}

// ProductStats 是商品的評價統計。
func (m *Module) ProductStats(ctx context.Context, productID uuid.UUID) (ProductStats, error) {
	return m.read.ProductStats(ctx, productID)
}

// StoreStats 是店家的評價統計。
func (m *Module) StoreStats(ctx context.Context, storeID int64) (StoreStats, error) {
	return m.read.StoreStats(ctx, storeID)
}

// StoreRatingStats 批次回傳多家店的評分（1 到 MaxStoreRatingStatsBatch 家、只回有公開評價的店、失敗回錯誤）。
func (m *Module) StoreRatingStats(ctx context.Context, storeIDs []int64) (map[int64]StoreRating, error) {
	return m.read.StoreRatingStats(ctx, storeIDs)
}

// SweepPurge 補排 buyer.pub_inactive_buyers() 中又還有評價列的買家的清除 job（保底掃描的內容，給 worker 與測試呼叫）。
func (m *Module) SweepPurge(ctx context.Context) (int, error) { return m.purge.Sweep(ctx) }

// OnBuyerDeletionRequested 是買家進入刪除中時同 transaction 的訂閱者（單體規則 4 的原子狀態變更）：排 review.purge_author job
// （評價從這個 transaction 提交起不可讀、不計分，由公開述詞 join buyer.pub_inactive_buyers() 提供，不複製狀態）。不在這裡刪列：
// 刪帳者的評價筆數沒有上限。鎖的順序 identity → buyer → seller → review：accountdeletion 在派發事件之前先鎖完買家與店家。
func (m *Module) OnBuyerDeletionRequested(ctx context.Context, e buyer.BuyerDeletionRequested) error {
	return m.purge.EnqueuePurge(ctx, e.BuyerID)
}

// OnBuyerDeleted 是買家關閉時同 transaction 的訂閱者：同 OnBuyerDeletionRequested（冪等）。沒有開啟中的訂單時買家直接關閉，只發這個
// 事件、沒有 BuyerDeletionRequested，所以兩個事件都要訂。
func (m *Module) OnBuyerDeleted(ctx context.Context, e buyer.BuyerDeleted) error {
	return m.purge.EnqueuePurge(ctx, e.BuyerID)
}

// PurgeAuthor 刪除買家的評價（分批，冪等）。它是 review.purge_author job 的內容，給 worker 與測試呼叫。
func (m *Module) PurgeAuthor(ctx context.Context, buyerID int64) error {
	return m.purge.Purge(ctx, buyerID)
}

// ReviewForRelay 讀單則評價的原始列，不套公開可讀述詞（事件的 payload 要這則評價現在的內容），Public 是現在是否公開可讀；已清除的是 NotFound。
func (m *Module) ReviewForRelay(ctx context.Context, id uuid.UUID) (RelayReview, error) {
	return m.read.ReviewForRelay(ctx, id)
}

// ReviewStore 回評價所屬的店與它現在是否公開可讀，不套公開可讀述詞（隱藏或作者停用的評價仍回店家）；不存在是 NotFound。
// 給 httpapi 在回覆前推導店家：店主才進得了 Reply 取得 REVIEW_NOT_REPLYABLE，其他人依 Public 分流，不洩漏不公開評價的存在。
func (m *Module) ReviewStore(ctx context.Context, id uuid.UUID) (ReviewStore, error) {
	return m.read.ReviewStore(ctx, id)
}

// AddWorkers 登記 River worker（刪帳清除與其保底掃描、評分投影與其全量對帳）。由 internal/app 接上。
func (m *Module) AddWorkers(workers *river.Workers) {
	purge.AddWorkers(workers, m.purge)
	evidence.AddWorkers(workers, m.evidence)
	rating.AddWorkers(workers, m.rating)
}

// PeriodicJobs 回傳週期排程：刪帳清除的保底掃描、評分投影的處理輪與全量對帳。
func (m *Module) PeriodicJobs() []*river.PeriodicJob {
	return slices.Concat(purge.PeriodicJobs(), rating.PeriodicJobs(), evidence.PeriodicJobs())
}

// RunRatingProjection 處理一輪到期的評分待重算列（週期 job 的內容；測試與維運也可直接呼叫）：每個商品鎖 catalog 商品列、重算、寫回絕對值並清快取。
func (m *Module) RunRatingProjection(ctx context.Context) error { return m.rating.Run(ctx) }

// ReconcileRatings 把每個有評價的商品登記為待重算，回傳登記的商品數；補買家停用或復用等不經評價寫入的統計變動。
func (m *Module) ReconcileRatings(ctx context.Context) (int, error) { return m.rating.Reconcile(ctx) }

// OnMeasureCreated 是 seller 建立內容下架措施時同 transaction 的訂閱者（單體規則 4 的原子狀態變更）：只處理店家對評價的回覆（Contents 裡種類是 REVIEW_REPLY 的對象），
// 鎖住列並核對歸屬，不存複本（讀取述詞 join seller.pub_content_takedowns()，A6-D21）；對象不是措施的店家的評價回覆時回 *TakedownContentError 讓措施回滾。
// 鎖的順序 seller → review（moderation 的 Decide 先建立措施、後寫案件列）。
func (m *Module) OnMeasureCreated(ctx context.Context, e seller.MeasureCreated) error {
	if e.Kind != seller.MeasureContentTakedown {
		return nil
	}
	var refs []evidence.Ref
	for _, c := range e.Contents {
		if c.Kind != contentkind.ReviewReply {
			continue
		}
		if _, referenced := e.EvidenceSnapshots[c]; !referenced {
			refs = append(refs, evidence.Ref{Kind: c.Kind, ID: c.ID})
		}
	}
	if len(refs) > 0 && e.EvidenceSnapshots == nil {
		return errors.New("review: MeasureCreated evidence references must be writable")
	}
	if err := m.write.TakedownCreated(ctx, e); err != nil {
		return err
	}
	for ref, evidenceRef := range e.EvidenceSnapshots {
		if evidenceRef.OwnerKind == seller.EvidenceOwnerReview && ref.Kind == contentkind.ReviewReply {
			if err := m.evidence.HoldEvidenceSnapshot(ctx, evidenceRef.SnapshotID, "MEASURE", e.MeasureID); err != nil {
				return err
			}
		}
	}
	if len(refs) == 0 {
		return nil
	}
	rows, err := m.evidence.Freeze(ctx, evidence.FreezeInput{CaptureID: e.MeasureID, Holder: preservation.Holder{Kind: preservation.HolderMeasure, ID: e.MeasureID}, AccountID: e.AccountID, CapturedAt: e.OccurredAt, Refs: refs})
	if err != nil {
		return err
	}
	for _, row := range rows {
		ref := seller.ContentRef{Kind: seller.ContentKind(row.Kind), ID: row.ContentID}
		e.EvidenceSnapshots[ref] = seller.EvidenceSnapshotRef{OwnerKind: seller.EvidenceOwnerReview, SnapshotID: row.ID}
	}
	return nil
}

func (m *Module) FreezeEvidence(ctx context.Context, in EvidenceFreezeInput) error {
	_, err := m.evidence.Freeze(ctx, in)
	return err
}

func (m *Module) FreezeEvidenceSnapshots(ctx context.Context, in EvidenceFreezeInput) ([]EvidenceSnapshot, error) {
	return m.evidence.Freeze(ctx, in)
}

func (m *Module) EvidenceSnapshots(ctx context.Context, ids []uuid.UUID) ([]EvidenceSnapshot, error) {
	return m.evidence.Snapshots(ctx, ids)
}

func (m *Module) EvidenceSnapshotsByIDs(ctx context.Context, ids []uuid.UUID) ([]EvidenceSnapshot, error) {
	return m.evidence.SnapshotsByIDs(ctx, ids)
}

func (m *Module) HoldEvidenceSnapshot(ctx context.Context, id uuid.UUID, holderKind string, holderID uuid.UUID) error {
	return m.evidence.HoldEvidenceSnapshot(ctx, id, holderKind, holderID)
}

func (m *Module) EvidenceExcerpts(ctx context.Context, ids []uuid.UUID, excerptRunes int32) ([]EvidenceExcerpt, error) {
	return m.evidence.Excerpts(ctx, ids, excerptRunes)
}

func (m *Module) CleanupEvidence(ctx context.Context) (int64, error) { return m.evidence.Cleanup(ctx) }

// OnMeasureRevoked 是 seller 撤銷措施時同 transaction 的訂閱者：鎖住列，內容立即回到可見（另一個生效中的措施仍下架它時，讀取述詞照樣遮住）。
func (m *Module) OnMeasureRevoked(ctx context.Context, e seller.MeasureRevoked) error {
	if err := m.write.TakedownRevoked(ctx, e); err != nil {
		return err
	}
	return nil
}
