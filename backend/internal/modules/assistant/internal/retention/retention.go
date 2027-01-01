package retention

import (
	"context"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	platformretention "github.com/Will413028/hawkr/backend/internal/platform/retention"
)

const (
	KindPurgeExpiredChats = "assistant.purge_expired_chats"
	PageSize              = 200
	ChatRetention         = 90 * 24 * time.Hour
	sweepInterval         = 24 * time.Hour
	sweepMaxAttempts      = 3
	eraseSweepBatch       = 100
	EraseSweepInterval    = 15 * time.Minute
)

const (
	deleteBuyerSessions   = `DELETE FROM assistant.sessions WHERE user_id = $1`
	deleteBuyerUserStates = `DELETE FROM assistant.user_states WHERE user_id = $1`
	lockBuyerSessions     = `SELECT id FROM assistant.sessions WHERE user_id = $1 ORDER BY app_name, id FOR UPDATE`
	lockBuyerUserStates   = `SELECT app_name FROM assistant.user_states WHERE user_id = $1 ORDER BY app_name FOR UPDATE`
	lockExpiredSessions   = `SELECT app_name, user_id, id, updated_at FROM assistant.sessions
WHERE updated_at <= $1 AND (updated_at, app_name, user_id, id) > ($2, $3, $4, $5)
ORDER BY updated_at, app_name, user_id, id
LIMIT $6
FOR UPDATE SKIP LOCKED`
	deleteSessions = `DELETE FROM assistant.sessions
WHERE (app_name, user_id, id) IN (SELECT * FROM unnest($1::text[], $2::text[], $3::text[]))`
	listErasableChatOwners = `SELECT user_id FROM (
    SELECT user_id FROM assistant.sessions
    UNION
    SELECT user_id FROM assistant.user_states
) AS owners
WHERE user_id > $1
  AND user_id IN (SELECT buyer_id::text FROM buyer.pub_erasable_buyers())
ORDER BY user_id
LIMIT $2`
)

type Deps struct {
	DB            *db.DB
	Jobs          jobs.Enqueuer
	BuyerAccounts func(context.Context, []ids.BuyerID) (map[ids.BuyerID]uuid.UUID, error)
	Now           func() time.Time
	Logger        *slog.Logger
	Preservation  *preservation.Module
}

type Service struct {
	d    Deps
	gate platformretention.Gate
}

func New(d Deps) *Service {
	return &Service{d: d, gate: platformretention.NewBuyerGate(d.Preservation, d.BuyerAccounts)}
}

type step struct {
	name   string
	tables []string
	lock   string
	query  string
}

var steps = []step{
	{"對話", []string{"sessions"}, lockBuyerSessions, deleteBuyerSessions},
	{"跨對話狀態", []string{"user_states"}, lockBuyerUserStates, deleteBuyerUserStates},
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

var purgeBuyerHolds = platformretention.Policy[ids.BuyerID]{Job: "assistant.purge_buyer", Buyers: platformretention.Self[ids.BuyerID]}

var expiredChatHolds = platformretention.Policy[ownedSession]{
	Job:    KindPurgeExpiredChats,
	Buyers: func(e ownedSession) []ids.BuyerID { return platformretention.Self(e.buyerID) },
}

type ownedSession struct {
	buyerID ids.BuyerID
	session expiredSession
}

func buyerOf(userID string) (ids.BuyerID, error) {
	id, err := ids.Parse[ids.BuyerID](userID)
	if err != nil || len(userID) != 36 || id.IsZero() {
		return ids.BuyerID{}, fmt.Errorf("retention：對話的使用者 %q 不是買家 ID：%w", userID, err)
	}
	return id, nil
}

type EraseBuyerArgs struct {
	BuyerID ids.BuyerID `json:"buyer_id" river:"unique"`
}

func (EraseBuyerArgs) Kind() string { return "assistant.purge_buyer" }

func (EraseBuyerArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(10) }

func (s *Service) EnqueueErase(ctx context.Context, buyerID ids.BuyerID) error {
	if buyerID.IsZero() {
		return fmt.Errorf("retention：可清除的買家 %s 不合法", buyerID)
	}
	opts := EraseBuyerArgs{}.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, EraseBuyerArgs{BuyerID: buyerID}, &opts)
}

func (s *Service) Erase(ctx context.Context, buyerID ids.BuyerID) error {
	userID := buyerID.String()
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		conn := s.d.DB.Conn(ctx)
		for _, st := range steps {
			if _, err := conn.Exec(ctx, st.lock, userID); err != nil {
				return fmt.Errorf("retention：鎖定買家 %s 的%s：%w", buyerID, st.name, err)
			}
		}
		releasable, err := purgeBuyerHolds.Releasable(ctx, s.gate, buyerID)
		if err != nil || !releasable {
			return err
		}
		for _, st := range steps {
			if _, err := conn.Exec(ctx, st.query, userID); err != nil {
				return fmt.Errorf("retention：清除買家 %s 的%s：%w", buyerID, st.name, err)
			}
		}
		return nil
	})
}

func (s *Service) SweepErase(ctx context.Context) (int, error) {
	total, err := jobs.EnqueuePages(ctx, s.d.DB, eraseSweepBatch, func(ctx context.Context, after string) ([]string, error) {
		rows, err := s.d.DB.Conn(ctx).Query(ctx, listErasableChatOwners, after, eraseSweepBatch)
		if err != nil {
			return nil, err
		}
		return pgx.CollectRows(rows, pgx.RowTo[string])
	}, func(ctx context.Context, userID string) error {
		buyerID, err := buyerOf(userID)
		if err != nil {
			return err
		}
		return s.EnqueueErase(ctx, buyerID)
	})
	if err != nil {
		return total, fmt.Errorf("retention：補清對話：%w", err)
	}
	return total, nil
}

type ExpiredCursor struct {
	UpdatedAt time.Time `json:"updated_at"`
	AppName   string    `json:"app_name"`
	UserID    string    `json:"user_id"`
	ID        string    `json:"id"`
}

type expiredSession struct {
	AppName   string
	UserID    string
	ID        string
	UpdatedAt time.Time
}

func (s *Service) PurgeExpiredPage(ctx context.Context, after ExpiredCursor) (*ExpiredCursor, error) {
	var next *ExpiredCursor
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		next = nil
		conn := s.d.DB.Conn(ctx)
		rows, err := conn.Query(ctx, lockExpiredSessions, s.d.Now().Add(-ChatRetention), after.UpdatedAt, after.AppName, after.UserID, after.ID, PageSize)
		if err != nil {
			return err
		}
		expired, err := pgx.CollectRows(rows, pgx.RowToStructByPos[expiredSession])
		if err != nil || len(expired) == 0 {
			return err
		}
		owned := make([]ownedSession, len(expired))
		for i, e := range expired {
			buyerID, err := buyerOf(e.UserID)
			if err != nil {
				return err
			}
			owned[i] = ownedSession{buyerID: buyerID, session: e}
		}
		free, _, err := expiredChatHolds.Split(ctx, s.gate, owned)
		if err != nil {
			return err
		}
		var apps, users, ids []string
		for _, o := range free {
			apps, users, ids = append(apps, o.session.AppName), append(users, o.session.UserID), append(ids, o.session.ID)
		}
		if len(ids) > 0 {
			if _, err := conn.Exec(ctx, deleteSessions, apps, users, ids); err != nil {
				return err
			}
		}
		if len(expired) == PageSize {
			last := expired[len(expired)-1]
			next = &ExpiredCursor{UpdatedAt: last.UpdatedAt, AppName: last.AppName, UserID: last.UserID, ID: last.ID}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("retention：刪除到期對話：%w", err)
	}
	return next, nil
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
	return jobs.WorkPages(ctx, w.s.d.Logger, w.s.PurgeExpiredPage)
}

type eraseBuyerWorker struct {
	river.WorkerDefaults[EraseBuyerArgs]
	s *Service
}

func (w *eraseBuyerWorker) Work(ctx context.Context, job *river.Job[EraseBuyerArgs]) error {
	return w.s.Erase(ctx, job.Args.BuyerID)
}

type EraseSweepArgs struct{}

func (EraseSweepArgs) Kind() string { return "assistant.purge_buyer_sweep" }

func (EraseSweepArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(EraseSweepInterval)
	o.MaxAttempts = 1
	return o
}

type eraseSweepWorker struct {
	river.WorkerDefaults[EraseSweepArgs]
	s *Service
}

func (w *eraseSweepWorker) Work(ctx context.Context, _ *river.Job[EraseSweepArgs]) error {
	_, err := w.s.SweepErase(ctx)
	return err
}

func (w *eraseSweepWorker) Timeout(*river.Job[EraseSweepArgs]) time.Duration { return time.Minute }

func (s *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &purgeExpiredChatsWorker{s: s})
	river.AddWorker(workers, &eraseBuyerWorker{s: s})
	river.AddWorker(workers, &eraseSweepWorker{s: s})
}

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(sweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return PurgeExpiredChatsArgs{}, nil },
			&river.PeriodicJobOpts{ID: KindPurgeExpiredChats, RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(EraseSweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return EraseSweepArgs{}, nil },
			&river.PeriodicJobOpts{ID: "assistant.purge_buyer_sweep", RunOnStart: true},
		),
	}
}
