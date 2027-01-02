package retention

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/refimage"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/run"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	platformretention "github.com/Will413028/hawkr/backend/internal/platform/retention"
)

type Service struct {
	db        *db.DB
	media     refimage.Media
	jobs      jobs.Enqueuer
	orders    Orders
	canceller run.Canceller
	logger    *slog.Logger
	now       func() time.Time
	parties   platformretention.PartyAccounts
	gate      platformretention.Gate
}

type Deps struct {
	DB           *db.DB
	Media        refimage.Media
	Jobs         jobs.Enqueuer
	Orders       Orders
	Canceller    run.Canceller
	Logger       *slog.Logger
	Now          func() time.Time
	Parties      platformretention.PartyAccounts
	Preservation *preservation.Module
}

func New(d Deps) *Service {
	return &Service{
		db: d.DB, media: d.Media, jobs: d.Jobs, orders: d.Orders, canceller: d.Canceller, logger: d.Logger, now: d.Now,
		parties: d.Parties, gate: platformretention.NewGate(d.Preservation, d.Parties),
	}
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.db.Conn(ctx)) }

const eraseRequestBatch = 100

type eraseBatch struct {
	buyerID             ids.BuyerID
	requests, clearable []uuid.UUID
}

type step struct {
	name      string
	tables    []string
	afterLast bool
	run       func(ctx context.Context, s *Service, q *store.Queries, b eraseBatch) (int64, error)
}

var exempt = map[string]string{
	"turns": "對話與需求刪除時 ON DELETE CASCADE 連帶刪除（conversation_id、request_id 都是 CASCADE）",
}

var steps = []step{
	{name: "run", tables: []string{"agent_runs"}, run: func(ctx context.Context, _ *Service, q *store.Queries, b eraseBatch) (int64, error) {
		return q.DeleteBuyerRuns(ctx, store.DeleteBuyerRunsParams{BuyerID: b.buyerID, RequestIds: b.requests})
	}},
	{name: "對話", tables: []string{"conversations"}, run: func(ctx context.Context, _ *Service, q *store.Queries, b eraseBatch) (int64, error) {
		return q.DeleteBuyerConversations(ctx, store.DeleteBuyerConversationsParams{BuyerID: b.buyerID, RequestIds: b.requests})
	}},
	{name: "參考圖", tables: []string{"request_reference_images"}, run: func(ctx context.Context, s *Service, q *store.Queries, b eraseBatch) (int64, error) {
		return refimage.DeleteOfBuyer(ctx, q, s.media, b.buyerID, b.clearable, s.now())
	}},
	{name: "報價清單", run: func(ctx context.Context, _ *Service, q *store.Queries, b eraseBatch) (int64, error) {
		return q.DeleteBuyerShortlists(ctx, store.DeleteBuyerShortlistsParams{BuyerID: &b.buyerID, RequestIds: b.clearable})
	}},
	{name: "未發布的需求", tables: []string{"requests"}, run: func(ctx context.Context, _ *Service, q *store.Queries, b eraseBatch) (int64, error) {
		return q.DeleteUnpublishedBuyerRequests(ctx, store.DeleteUnpublishedBuyerRequestsParams{BuyerID: &b.buyerID, RequestIds: b.requests})
	}},
	{name: "候選集", tables: []string{"candidate_sets"}, run: func(ctx context.Context, _ *Service, q *store.Queries, b eraseBatch) (int64, error) {
		n, err := q.DeleteBuyerCandidateSets(ctx, store.DeleteBuyerCandidateSetsParams{BuyerID: b.buyerID.UUID(), RequestIds: b.clearable})
		if err != nil {
			return 0, err
		}
		m, err := q.AnonymizeBuyerCandidateSets(ctx, store.AnonymizeBuyerCandidateSetsParams{BuyerID: &b.buyerID, RequestIds: b.clearable})
		return n + m, err
	}},
	{name: "核准", tables: []string{"rfq_publication_approvals"}, run: func(ctx context.Context, _ *Service, q *store.Queries, b eraseBatch) (int64, error) {
		n, err := q.DeleteUnexecutedApprovals(ctx, b.clearable)
		if err != nil {
			return 0, err
		}
		if err := scrubRevisions(ctx, q, b.clearable); err != nil {
			return 0, err
		}
		m, err := q.AnonymizeBuyerApprovals(ctx, store.AnonymizeBuyerApprovalsParams{BuyerID: &b.buyerID, RequestIds: b.clearable})
		return n + m, err
	}},
	{name: "發布", tables: []string{"rfq_publications"}, run: func(ctx context.Context, _ *Service, q *store.Queries, b eraseBatch) (int64, error) {
		return q.AnonymizeBuyerPublications(ctx, store.AnonymizeBuyerPublicationsParams{BuyerID: &b.buyerID, RequestIds: b.clearable})
	}},
	{name: "接受單", tables: []string{"buyer_quote_acceptances"}, run: func(ctx context.Context, _ *Service, q *store.Queries, b eraseBatch) (int64, error) {
		return q.AnonymizeBuyerAcceptances(ctx, store.AnonymizeBuyerAcceptancesParams{BuyerID: &b.buyerID, RequestIds: b.clearable})
	}},
	{name: "已發布的需求", tables: []string{"requests"}, run: func(ctx context.Context, _ *Service, q *store.Queries, b eraseBatch) (int64, error) {
		return q.AnonymizeBuyerRequests(ctx, store.AnonymizeBuyerRequestsParams{BuyerID: &b.buyerID, RequestIds: b.clearable})
	}},
	{name: "刪掉的送出鍵", tables: []string{"deleted_run_keys"}, afterLast: true, run: func(ctx context.Context, _ *Service, q *store.Queries, b eraseBatch) (int64, error) {
		return q.DeleteBuyerDeletedRunKeys(ctx, b.buyerID)
	}},
	{name: "額度", tables: []string{"usage"}, afterLast: true, run: func(ctx context.Context, _ *Service, q *store.Queries, b eraseBatch) (int64, error) {
		return q.DeleteBuyerUsage(ctx, b.buyerID)
	}},
}

func Covered() map[string]string {
	out := map[string]string{}
	for _, st := range steps {
		for _, t := range st.tables {
			out[t] = st.name
		}
	}
	for t, why := range exempt {
		out[t] = "豁免：" + why
	}
	return out
}

func (s *Service) StopBuyer(ctx context.Context, buyerID ids.BuyerID) error {
	if err := s.canceller.CancelAllOfBuyer(ctx, buyerID); err != nil {
		return fmt.Errorf("retention：停止買家 %s 的 run：%w", buyerID, err)
	}
	return s.EnqueueHide(ctx, buyerID)
}

func (s *Service) Erase(ctx context.Context, buyerID ids.BuyerID) error {
	if err := s.Hide(ctx, buyerID); err != nil {
		return err
	}
	after := uuid.Nil()
	for {
		next, err := s.eraseRequestsAfter(ctx, buyerID, after)
		if err != nil || next == uuid.Nil() {
			return err
		}
		after = next
	}
}

func (s *Service) eraseRequestsAfter(ctx context.Context, buyerID ids.BuyerID, after uuid.UUID) (uuid.UUID, error) {
	var next uuid.UUID
	err := s.db.InTx(ctx, func(ctx context.Context) error {
		next = uuid.Nil()
		q := store.New(s.db.Conn(ctx))
		ids, err := q.ListBuyerRequestIDs(ctx, store.ListBuyerRequestIDsParams{BuyerID: buyerID.UUID(), AfterID: after, MaxRows: eraseRequestBatch})
		if err != nil {
			return fmt.Errorf("retention：讀取買家 %s 的需求：%w", buyerID, err)
		}
		if _, err := q.LockBuyerRuns(ctx, store.LockBuyerRunsParams{BuyerID: buyerID, RequestIds: ids}); err != nil {
			return fmt.Errorf("retention：鎖買家 %s 的 run：%w", buyerID, err)
		}
		if _, err := q.LockBuyerRevisions(ctx, store.LockBuyerRevisionsParams{BuyerID: &buyerID, RequestIds: ids}); err != nil {
			return fmt.Errorf("retention：鎖買家 %s 的需求版本：%w", buyerID, err)
		}
		if _, err := q.LockBuyerRequests(ctx, store.LockBuyerRequestsParams{BuyerID: &buyerID, RequestIds: ids}); err != nil {
			return fmt.Errorf("retention：鎖買家 %s 的需求：%w", buyerID, err)
		}
		shared, err := q.ListBuyerRequestStores(ctx, store.ListBuyerRequestStoresParams{BuyerID: &buyerID, RequestIds: ids})
		if err != nil {
			return fmt.Errorf("retention：讀取買家 %s 往來的店家：%w", buyerID, err)
		}
		releasable, err := purgeBuyerHolds.Releasable(ctx, s.gate, requester{buyerID: buyerID})
		if err != nil || !releasable {
			return heldError(err)
		}
		rows := make([]requester, len(shared))
		for i, r := range shared {
			rows[i] = requester{buyerID: buyerID, storeID: r.StoreID, requestID: r.RequestID}
		}
		_, held, err := purgeBuyerHolds.Split(ctx, s.gate, rows)
		if err != nil {
			return heldError(err)
		}
		kept := []uuid.UUID{}
		for _, r := range held {
			if !slices.Contains(kept, r.requestID) {
				kept = append(kept, r.requestID)
			}
		}
		b := eraseBatch{buyerID: buyerID, requests: ids, clearable: slices.DeleteFunc(slices.Clone(ids), func(id uuid.UUID) bool { return slices.Contains(kept, id) })}
		more := len(ids) == eraseRequestBatch
		for _, st := range steps {
			if st.afterLast && more {
				continue
			}
			if _, err := st.run(ctx, s, q, b); err != nil {
				return fmt.Errorf("retention：清除買家 %s 的%s：%w", buyerID, st.name, err)
			}
		}
		if more {
			next = ids[len(ids)-1]
		}
		return nil
	})
	return next, err
}

type requester struct {
	buyerID   ids.BuyerID
	storeID   ids.StoreID
	requestID uuid.UUID
}

func requesterBuyers(r requester) []ids.BuyerID {
	if r.buyerID.IsZero() {
		return nil
	}
	return []ids.BuyerID{r.buyerID}
}

func requesterStores(r requester) []ids.StoreID {
	if r.storeID.IsZero() {
		return nil
	}
	return []ids.StoreID{r.storeID}
}

var purgeBuyerHolds = platformretention.Policy[requester]{Job: "procurement.purge_buyer", Buyers: requesterBuyers, Stores: requesterStores}

var expireConversationHolds = platformretention.Policy[requester]{Job: KindExpireConversationsSweep, Buyers: requesterBuyers, Stores: requesterStores}

var clearAcceptanceHolds = platformretention.Policy[requester]{Job: KindClearAcceptanceData, Buyers: requesterBuyers, Stores: requesterStores}

func heldError(err error) error {
	if err != nil {
		return fmt.Errorf("retention：讀取依法保留：%w", err)
	}
	return nil
}

func (s *Service) requestHeld(ctx context.Context, q *store.Queries, policy platformretention.Policy[requester], buyerID *ids.BuyerID, requestID uuid.UUID, extraStores ...ids.StoreID) (bool, error) {
	stores, err := q.ListRequestStores(ctx, requestID)
	if err != nil {
		return false, fmt.Errorf("retention：讀取需求 %s 往來的店家：%w", requestID, err)
	}
	stores = append(stores, extraStores...)
	var buyer ids.BuyerID
	if buyerID != nil {
		buyer = *buyerID
	}
	rows := []requester{{buyerID: buyer}}
	for _, id := range stores {
		rows = append(rows, requester{storeID: id})
	}
	_, held, err := policy.Split(ctx, s.gate, rows)
	if err != nil {
		return false, heldError(err)
	}
	return len(held) > 0, nil
}
