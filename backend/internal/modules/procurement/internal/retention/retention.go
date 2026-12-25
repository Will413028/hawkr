package retention

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/refimage"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/run"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

type Service struct {
	db        *db.DB
	media     refimage.Media
	jobs      jobs.Enqueuer
	orders    Orders
	canceller run.Canceller
	logger    *slog.Logger
	now       func() time.Time
	parties   preservation.PartyAccounts
	pres      *preservation.Registry
}

type Deps struct {
	DB        *db.DB
	Media     refimage.Media
	Jobs      jobs.Enqueuer
	Orders    Orders
	Canceller run.Canceller
	Logger    *slog.Logger
	Now       func() time.Time
	Parties   preservation.PartyAccounts
}

func New(d Deps) *Service {
	return &Service{
		db: d.DB, media: d.Media, jobs: d.Jobs, orders: d.Orders, canceller: d.Canceller, logger: d.Logger, now: d.Now,
		parties: d.Parties, pres: preservation.New(d.DB, d.Now),
	}
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.db.Conn(ctx)) }

type step struct {
	name   string
	tables []string
	run    func(ctx context.Context, s *Service, q *store.Queries, buyerID int64, kept []uuid.UUID) (int64, error)
}

var exempt = map[string]string{
	"turns": "對話與需求刪除時 ON DELETE CASCADE 連帶刪除（conversation_id、request_id 都是 CASCADE）",
}

var steps = []step{
	{"run", []string{"agent_runs"}, func(ctx context.Context, _ *Service, q *store.Queries, b int64, kept []uuid.UUID) (int64, error) {
		return q.DeleteBuyerRuns(ctx, b)
	}},
	{"修訂與需求的鎖", nil, func(ctx context.Context, _ *Service, q *store.Queries, b int64, kept []uuid.UUID) (int64, error) {
		if _, err := q.LockBuyerRevisions(ctx, &b); err != nil {
			return 0, err
		}
		_, err := q.LockBuyerRequests(ctx, &b)
		return 0, err
	}},
	{"對話", []string{"conversations"}, func(ctx context.Context, _ *Service, q *store.Queries, b int64, kept []uuid.UUID) (int64, error) {
		return q.DeleteBuyerConversations(ctx, b)
	}},
	{"參考圖", []string{"request_reference_images"}, func(ctx context.Context, s *Service, q *store.Queries, b int64, kept []uuid.UUID) (int64, error) {
		return refimage.DeleteOfBuyer(ctx, q, s.media, b, kept, s.now())
	}},
	{"報價清單", nil, func(ctx context.Context, _ *Service, q *store.Queries, b int64, kept []uuid.UUID) (int64, error) {
		return q.DeleteBuyerShortlists(ctx, store.DeleteBuyerShortlistsParams{BuyerID: &b, KeptRequests: kept})
	}},
	{"未發布的需求", []string{"requests"}, func(ctx context.Context, _ *Service, q *store.Queries, b int64, kept []uuid.UUID) (int64, error) {
		return q.DeleteUnpublishedBuyerRequests(ctx, &b)
	}},
	{"候選集", []string{"candidate_sets"}, func(ctx context.Context, _ *Service, q *store.Queries, b int64, kept []uuid.UUID) (int64, error) {
		n, err := q.DeleteBuyerCandidateSets(ctx, store.DeleteBuyerCandidateSetsParams{BuyerID: b, KeptRequests: kept})
		if err != nil {
			return 0, err
		}
		m, err := q.AnonymizeBuyerCandidateSets(ctx, store.AnonymizeBuyerCandidateSetsParams{BuyerID: &b, KeptRequests: kept})
		return n + m, err
	}},
	{"核准", []string{"rfq_publication_approvals"}, func(ctx context.Context, _ *Service, q *store.Queries, b int64, kept []uuid.UUID) (int64, error) {
		requests, err := q.LockBuyerRequests(ctx, &b)
		if err != nil {
			return 0, err
		}
		requests = slices.DeleteFunc(requests, func(id uuid.UUID) bool { return slices.Contains(kept, id) })
		n, err := q.DeleteUnexecutedApprovals(ctx, requests)
		if err != nil {
			return 0, err
		}
		if err := scrubRevisions(ctx, q, requests); err != nil {
			return 0, err
		}
		m, err := q.AnonymizeBuyerApprovals(ctx, store.AnonymizeBuyerApprovalsParams{BuyerID: &b, KeptRequests: kept})
		return n + m, err
	}},
	{"發布", []string{"rfq_publications"}, func(ctx context.Context, _ *Service, q *store.Queries, b int64, kept []uuid.UUID) (int64, error) {
		return q.AnonymizeBuyerPublications(ctx, store.AnonymizeBuyerPublicationsParams{BuyerID: &b, KeptRequests: kept})
	}},
	{"接受單", []string{"buyer_quote_acceptances"}, func(ctx context.Context, _ *Service, q *store.Queries, b int64, kept []uuid.UUID) (int64, error) {
		return q.AnonymizeBuyerAcceptances(ctx, store.AnonymizeBuyerAcceptancesParams{BuyerID: &b, KeptRequests: kept})
	}},
	{"已發布的需求", []string{"requests"}, func(ctx context.Context, _ *Service, q *store.Queries, b int64, kept []uuid.UUID) (int64, error) {
		return q.AnonymizeBuyerRequests(ctx, store.AnonymizeBuyerRequestsParams{BuyerID: &b, KeptRequests: kept})
	}},
	{"刪掉的送出鍵", []string{"deleted_run_keys"}, func(ctx context.Context, _ *Service, q *store.Queries, b int64, kept []uuid.UUID) (int64, error) {
		return q.DeleteBuyerDeletedRunKeys(ctx, b)
	}},
	{"額度", []string{"usage"}, func(ctx context.Context, _ *Service, q *store.Queries, b int64, kept []uuid.UUID) (int64, error) {
		return q.DeleteBuyerUsage(ctx, b)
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

func (s *Service) StopBuyer(ctx context.Context, buyerID int64) error {
	if err := s.canceller.CancelAllOfBuyer(ctx, buyerID); err != nil {
		return fmt.Errorf("retention：停止買家 %d 的 run：%w", buyerID, err)
	}
	q := store.New(s.db.Conn(ctx))
	if _, err := q.MarkBuyerPublicationsDeactivated(ctx, store.MarkBuyerPublicationsDeactivatedParams{BuyerID: &buyerID, Now: s.now()}); err != nil {
		return fmt.Errorf("retention：收起買家 %d 的詢價：%w", buyerID, err)
	}
	return s.EnqueueHide(ctx, buyerID)
}

func (s *Service) Erase(ctx context.Context, buyerID int64) error {
	return s.db.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.db.Conn(ctx))
		if _, err := q.LockBuyerRuns(ctx, buyerID); err != nil {
			return fmt.Errorf("retention：鎖買家 %d 的 run：%w", buyerID, err)
		}
		if _, err := q.LockBuyerRevisions(ctx, &buyerID); err != nil {
			return fmt.Errorf("retention：鎖買家 %d 的需求版本：%w", buyerID, err)
		}
		if _, err := q.LockBuyerRequests(ctx, &buyerID); err != nil {
			return fmt.Errorf("retention：鎖買家 %d 的需求：%w", buyerID, err)
		}
		shared, err := q.ListBuyerRequestStores(ctx, &buyerID)
		if err != nil {
			return fmt.Errorf("retention：讀取買家 %d 往來的店家：%w", buyerID, err)
		}
		stores := make([]int64, len(shared))
		for i, r := range shared {
			stores[i] = r.StoreID
		}
		held, err := s.held(ctx, []int64{buyerID}, stores)
		if err != nil {
			return err
		}
		if held.Buyers[buyerID] {
			return nil
		}
		kept := []uuid.UUID{}
		for _, r := range shared {
			if held.Stores[r.StoreID] && !slices.Contains(kept, r.RequestID) {
				kept = append(kept, r.RequestID)
			}
		}
		for _, st := range steps {
			if _, err := st.run(ctx, s, q, buyerID, kept); err != nil {
				return fmt.Errorf("retention：清除買家 %d 的%s：%w", buyerID, st.name, err)
			}
		}
		return nil
	})
}

func (s *Service) held(ctx context.Context, buyerIDs, storeIDs []int64) (preservation.Parties, error) {
	held, err := s.pres.HeldParties(ctx, s.parties, buyerIDs, storeIDs, s.now().UTC())
	if err != nil {
		return preservation.Parties{}, fmt.Errorf("retention：讀取依法保留：%w", err)
	}
	return held, nil
}

func (s *Service) requestHeld(ctx context.Context, q *store.Queries, buyerID *int64, requestID uuid.UUID, extraStores ...int64) (bool, error) {
	stores, err := q.ListRequestStores(ctx, requestID)
	if err != nil {
		return false, fmt.Errorf("retention：讀取需求 %s 往來的店家：%w", requestID, err)
	}
	stores = append(stores, extraStores...)
	var buyers []int64
	if buyerID != nil {
		buyers = []int64{*buyerID}
	}
	held, err := s.held(ctx, buyers, stores)
	if err != nil {
		return false, err
	}
	for _, id := range stores {
		if held.Stores[id] {
			return true, nil
		}
	}
	return buyerID != nil && held.Buyers[*buyerID], nil
}
