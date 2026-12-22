package retention

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type Service struct {
	db  *db.DB
	now func() time.Time
	log *slog.Logger
}

func New(d *db.DB, now func() time.Time, log *slog.Logger) *Service {
	return &Service{db: d, now: now, log: log}
}

type step struct {
	name   string
	tables []string
	run    func(ctx context.Context, q *store.Queries, buyerID int64, now time.Time) (int64, error)
}

var exempt = map[string]string{
	"turns": "對話與需求刪除時 ON DELETE CASCADE 連帶刪除（conversation_id、request_id 都是 CASCADE）",
}

var steps = []step{
	{"run", []string{"agent_runs"}, func(ctx context.Context, q *store.Queries, b int64, _ time.Time) (int64, error) {
		return q.DeleteBuyerRuns(ctx, b)
	}},
	{"對話", []string{"conversations"}, func(ctx context.Context, q *store.Queries, b int64, _ time.Time) (int64, error) {
		return q.DeleteBuyerConversations(ctx, b)
	}},
	{"報價清單", nil, func(ctx context.Context, q *store.Queries, b int64, _ time.Time) (int64, error) {
		return q.DeleteBuyerShortlists(ctx, &b)
	}},
	{"未發布的需求", []string{"requests"}, func(ctx context.Context, q *store.Queries, b int64, _ time.Time) (int64, error) {
		return q.DeleteUnpublishedBuyerRequests(ctx, &b)
	}},
	{"已發布需求的收件明細", []string{"request_ship_tos"}, func(ctx context.Context, q *store.Queries, b int64, now time.Time) (int64, error) {
		return q.EraseBuyerShipTos(ctx, store.EraseBuyerShipTosParams{Now: now, BuyerID: &b})
	}},
	{"候選集", []string{"candidate_sets"}, func(ctx context.Context, q *store.Queries, b int64, _ time.Time) (int64, error) {
		n, err := q.DeleteBuyerCandidateSets(ctx, b)
		if err != nil {
			return 0, err
		}
		m, err := q.AnonymizeBuyerCandidateSets(ctx, &b)
		return n + m, err
	}},
	{"核准", []string{"rfq_publication_approvals"}, func(ctx context.Context, q *store.Queries, b int64, _ time.Time) (int64, error) {
		return q.AnonymizeBuyerApprovals(ctx, &b)
	}},
	{"發布", []string{"rfq_publications"}, func(ctx context.Context, q *store.Queries, b int64, _ time.Time) (int64, error) {
		return q.AnonymizeBuyerPublications(ctx, &b)
	}},
	{"接受單", []string{"buyer_quote_acceptances"}, func(ctx context.Context, q *store.Queries, b int64, _ time.Time) (int64, error) {
		return q.AnonymizeBuyerAcceptances(ctx, &b)
	}},
	{"已發布的需求", []string{"requests"}, func(ctx context.Context, q *store.Queries, b int64, _ time.Time) (int64, error) {
		return q.AnonymizeBuyerRequests(ctx, &b)
	}},
	{"額度", []string{"usage"}, func(ctx context.Context, q *store.Queries, b int64, _ time.Time) (int64, error) {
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

func (s *Service) OnBuyerDeleted(ctx context.Context, buyerID int64) error {
	q := store.New(s.db.Conn(ctx))
	now := s.now()
	for _, st := range steps {
		if _, err := st.run(ctx, q, buyerID, now); err != nil {
			return fmt.Errorf("retention：清除買家 %d 的%s：%w", buyerID, st.name, err)
		}
	}
	return nil
}
