package retention

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/refimage"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/run"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type Service struct {
	db        *db.DB
	media     refimage.Media
	jobs      jobs.Enqueuer
	orders    Orders
	canceller run.Canceller
	logger    *slog.Logger
	now       func() time.Time
}

type Deps struct {
	DB        *db.DB
	Media     refimage.Media
	Jobs      jobs.Enqueuer
	Orders    Orders
	Canceller run.Canceller
	Logger    *slog.Logger
	Now       func() time.Time
}

func New(d Deps) *Service {
	return &Service{db: d.DB, media: d.Media, jobs: d.Jobs, orders: d.Orders, canceller: d.Canceller, logger: d.Logger, now: d.Now}
}

type step struct {
	name   string
	tables []string
	run    func(ctx context.Context, s *Service, q *store.Queries, buyerID int64) (int64, error)
}

var exempt = map[string]string{
	"turns": "對話與需求刪除時 ON DELETE CASCADE 連帶刪除（conversation_id、request_id 都是 CASCADE）",
}

var steps = []step{
	{"run", []string{"agent_runs"}, func(ctx context.Context, _ *Service, q *store.Queries, b int64) (int64, error) {
		return q.DeleteBuyerRuns(ctx, b)
	}},
	{"修訂與需求的鎖", nil, func(ctx context.Context, _ *Service, q *store.Queries, b int64) (int64, error) {
		if _, err := q.LockBuyerRevisions(ctx, &b); err != nil {
			return 0, err
		}
		_, err := q.LockBuyerRequests(ctx, &b)
		return 0, err
	}},
	{"對話", []string{"conversations"}, func(ctx context.Context, _ *Service, q *store.Queries, b int64) (int64, error) {
		return q.DeleteBuyerConversations(ctx, b)
	}},
	{"參考圖", []string{"request_reference_images"}, func(ctx context.Context, s *Service, q *store.Queries, b int64) (int64, error) {
		return refimage.DeleteOfBuyer(ctx, q, s.media, b, s.now())
	}},
	{"報價清單", nil, func(ctx context.Context, _ *Service, q *store.Queries, b int64) (int64, error) {
		return q.DeleteBuyerShortlists(ctx, &b)
	}},
	{"未發布的需求", []string{"requests"}, func(ctx context.Context, _ *Service, q *store.Queries, b int64) (int64, error) {
		return q.DeleteUnpublishedBuyerRequests(ctx, &b)
	}},
	{"候選集", []string{"candidate_sets"}, func(ctx context.Context, _ *Service, q *store.Queries, b int64) (int64, error) {
		n, err := q.DeleteBuyerCandidateSets(ctx, b)
		if err != nil {
			return 0, err
		}
		m, err := q.AnonymizeBuyerCandidateSets(ctx, &b)
		return n + m, err
	}},
	{"核准", []string{"rfq_publication_approvals"}, func(ctx context.Context, _ *Service, q *store.Queries, b int64) (int64, error) {
		requests, err := q.LockBuyerRequests(ctx, &b)
		if err != nil {
			return 0, err
		}
		n, err := q.DeleteUnexecutedApprovals(ctx, requests)
		if err != nil {
			return 0, err
		}
		if err := scrubRevisions(ctx, q, requests); err != nil {
			return 0, err
		}
		m, err := q.AnonymizeBuyerApprovals(ctx, &b)
		return n + m, err
	}},
	{"發布", []string{"rfq_publications"}, func(ctx context.Context, _ *Service, q *store.Queries, b int64) (int64, error) {
		return q.AnonymizeBuyerPublications(ctx, &b)
	}},
	{"接受單", []string{"buyer_quote_acceptances"}, func(ctx context.Context, _ *Service, q *store.Queries, b int64) (int64, error) {
		return q.AnonymizeBuyerAcceptances(ctx, &b)
	}},
	{"已發布的需求", []string{"requests"}, func(ctx context.Context, _ *Service, q *store.Queries, b int64) (int64, error) {
		return q.AnonymizeBuyerRequests(ctx, &b)
	}},
	{"刪掉的送出鍵", []string{"deleted_run_keys"}, func(ctx context.Context, _ *Service, q *store.Queries, b int64) (int64, error) {
		return q.DeleteBuyerDeletedRunKeys(ctx, b)
	}},
	{"額度", []string{"usage"}, func(ctx context.Context, _ *Service, q *store.Queries, b int64) (int64, error) {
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
	for _, st := range steps {
		if _, err := st.run(ctx, s, q, buyerID); err != nil {
			return fmt.Errorf("retention：清除買家 %d 的%s：%w", buyerID, st.name, err)
		}
	}
	return nil
}
