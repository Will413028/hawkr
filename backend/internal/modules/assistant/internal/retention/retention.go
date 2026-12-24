package retention

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const (
	KindPurgeExpiredChats = "assistant.purge_expired_chats"
	PageSize              = 200
	ChatRetention         = 90 * 24 * time.Hour
	sweepInterval         = 24 * time.Hour
	sweepMaxAttempts      = 3
)

const (
	deleteBuyerSessions   = `DELETE FROM assistant.sessions WHERE user_id = $1`
	deleteBuyerUserStates = `DELETE FROM assistant.user_states WHERE user_id = $1`
	deleteExpiredSessions = `DELETE FROM assistant.sessions
WHERE (app_name, user_id, id) IN (
    SELECT app_name, user_id, id FROM assistant.sessions
    WHERE updated_at <= $1
    ORDER BY updated_at
    LIMIT $2
    FOR UPDATE SKIP LOCKED
)`
)

type Deps struct {
	DB     *db.DB
	Now    func() time.Time
	Logger *slog.Logger
}

type Service struct {
	db     *db.DB
	now    func() time.Time
	logger *slog.Logger
}

func New(d Deps) *Service {
	return &Service{db: d.DB, now: d.Now, logger: d.Logger}
}

type step struct {
	name   string
	tables []string
	query  string
}

var steps = []step{
	{"對話", []string{"sessions"}, deleteBuyerSessions},
	{"跨對話狀態", []string{"user_states"}, deleteBuyerUserStates},
}

var exempt = map[string]string{
	"events":     "隨 sessions 刪除 ON DELETE CASCADE 連帶刪除",
	"app_states": "全站共用狀態，不屬於任何買家",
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
	userID := strconv.FormatInt(buyerID, 10)
	for _, st := range steps {
		if _, err := s.db.Conn(ctx).Exec(ctx, st.query, userID); err != nil {
			return fmt.Errorf("retention：清除買家 %d 的%s：%w", buyerID, st.name, err)
		}
	}
	return nil
}

func (s *Service) PurgeExpiredPage(ctx context.Context, page int) (*int, error) {
	tag, err := s.db.Conn(ctx).Exec(ctx, deleteExpiredSessions, s.now().Add(-ChatRetention), PageSize)
	if err != nil {
		return nil, fmt.Errorf("retention：刪除到期對話：%w", err)
	}
	if tag.RowsAffected() < PageSize {
		return nil, nil
	}
	next := page + 1
	return &next, nil
}

type PurgeExpiredChatsArgs struct{}

func (PurgeExpiredChatsArgs) Kind() string { return KindPurgeExpiredChats }

func (PurgeExpiredChatsArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(sweepInterval)
	o.MaxAttempts = sweepMaxAttempts
	return o
}

type purgeExpiredChatsWorker struct {
	river.WorkerDefaults[PurgeExpiredChatsArgs]
	s *Service
}

func (w *purgeExpiredChatsWorker) Work(ctx context.Context, job *river.Job[PurgeExpiredChatsArgs]) error {
	return jobs.WorkPages(ctx, w.s.logger, job.JobRow, w.s.PurgeExpiredPage)
}

func (s *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &purgeExpiredChatsWorker{s: s})
}

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(sweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return PurgeExpiredChatsArgs{}, nil },
			&river.PeriodicJobOpts{ID: KindPurgeExpiredChats, RunOnStart: true},
		),
	}
}
