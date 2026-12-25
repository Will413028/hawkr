package assistant

import (
	"context"
	"embed"
	"io/fs"
	"iter"
	"log/slog"
	"strconv"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/preservation"

	"github.com/riverqueue/river"

	adkmodel "google.golang.org/adk/v2/model"

	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/adksession"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/buyeragent"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/feature"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/history"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/retention"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/turn"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

//go:embed db/migrations/*.sql db/migrations/atlas.sum
var migrationFiles embed.FS

func Migrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "db/migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

type Deps struct {
	DB *db.DB

	LLM adkmodel.LLM

	Orders OrderReader

	Buyers BuyerGuard

	Now func() time.Time
}

type BuyerGuard interface {
	LockNotClosed(ctx context.Context, buyerID int64) error
}

type BuyerErasable = buyer.BuyerErasable

type ExpiredChatCursor = retention.ExpiredCursor

const PurgePageSize = retention.PageSize

type RetentionDeps struct {
	DB      *db.DB
	Jobs    jobs.Enqueuer
	Parties preservation.PartyAccounts
	Now     func() time.Time
	Logger  *slog.Logger
}

type Retention struct{ svc *retention.Service }

func NewRetention(d RetentionDeps) *Retention {
	if d.DB == nil || d.Jobs == nil || d.Parties.Buyers == nil || d.Now == nil || d.Logger == nil {
		panic("assistant.NewRetention：缺少依賴")
	}
	return &Retention{svc: retention.New(retention.Deps{DB: d.DB, Jobs: d.Jobs, Parties: d.Parties, Now: d.Now, Logger: d.Logger})}
}

func (r *Retention) OnBuyerErasable(ctx context.Context, e BuyerErasable) error {
	return r.svc.EnqueueErase(ctx, e.BuyerID)
}

func (r *Retention) Erase(ctx context.Context, buyerID int64) error { return r.svc.Erase(ctx, buyerID) }

func (r *Retention) SweepErase(ctx context.Context) (int, error) { return r.svc.SweepErase(ctx) }

func (r *Retention) PurgeExpiredPage(ctx context.Context, after ExpiredChatCursor) (*ExpiredChatCursor, error) {
	return r.svc.PurgeExpiredPage(ctx, after)
}

func (r *Retention) AddWorkers(workers *river.Workers) { r.svc.AddWorkers(workers) }

func (r *Retention) PeriodicJobs() []*river.PeriodicJob { return retention.PeriodicJobs() }

type Module struct {
	feature  *feature.Service
	sessions *adksession.Service
	turns    *turn.Executor
}

func New(d Deps) *Module {
	if d.Buyers == nil {
		panic("assistant.New：Deps.Buyers 必填")
	}
	sessions := adksession.New(d.DB, openBuyerGuard(d.Buyers))
	if d.Now == nil {
		d.Now = time.Now //nolint:forbidigo // assigns the clock dependency without calling it
	}
	return &Module{
		feature:  feature.New(feature.Deps{}),
		sessions: sessions,
		turns:    turn.New(turn.Config{Sessions: sessions, Model: d.LLM, Orders: d.Orders, Now: d.Now}),
	}
}

func openBuyerGuard(buyers BuyerGuard) adksession.Guard {
	return func(ctx context.Context, userID string) error {
		buyerID, err := strconv.ParseInt(userID, 10, 64)
		if err != nil {
			return err
		}
		return buyers.LockNotClosed(ctx, buyerID)
	}
}

func (m *Module) Shutdown(ctx context.Context) error { return m.turns.Shutdown(ctx) }

func (m *Module) SubmitTurn(ctx context.Context, in SubmitTurnInput) (TurnRef, error) {
	return m.turns.Submit(ctx, in)
}

func (m *Module) WatchTurn(ctx context.Context, buyerID int64, turnID, cursor string) (iter.Seq2[TurnEvent, error], error) {
	return m.turns.Watch(ctx, buyerID, turnID, cursor)
}

func (m *Module) AbortTurn(buyerID int64, turnID string) { m.turns.Abort(buyerID, turnID) }

func (m *Module) LatestSession(ctx context.Context, buyerID int64) (History, error) {
	return history.Latest(ctx, m.sessions, buyerID)
}

type OrderReader = buyeragent.Orders

var ErrOrderNotFound = buyeragent.ErrOrderNotFound

const (
	AfterSaleReturn      = buyeragent.AfterSaleReturn
	AfterSaleNotReceived = buyeragent.AfterSaleNotReceived

	UnansweredRefundsWithoutReturn = buyeragent.UnansweredRefundsWithoutReturn
	UnansweredApprovesBuyerShips   = buyeragent.UnansweredApprovesBuyerShips
	UnansweredRefunds              = buyeragent.UnansweredRefunds
)

type (
	BuyerOrder      = buyeragent.Order
	BuyerOrderQuery = buyeragent.OrderQuery
	BuyerOrderList  = buyeragent.OrderList
	BuyerOrderItem  = buyeragent.OrderItem
	BuyerShipment   = buyeragent.Shipment
	BuyerAfterSale  = buyeragent.AfterSale
)

type (
	SubmitTurnInput = turn.SubmitInput
	TurnRef         = turn.Ref
	TurnEvent       = model.Event
)

type (
	History = model.History
	Message = model.Message
	Role    = model.Role
)

const (
	RoleUser      = model.RoleUser
	RoleAssistant = model.RoleAssistant
)

type Topic = model.Topic

const (
	TopicOrders       = model.TopicOrders
	TopicTracking     = model.TopicTracking
	TopicReturnPolicy = model.TopicReturnPolicy
	TopicChat         = model.TopicChat
)

type Tool = model.Tool

const (
	ToolGetMyOrders         = model.ToolGetMyOrders
	ToolGetBuyerOrderDetail = model.ToolGetBuyerOrderDetail
	ToolTrackMyPackage      = model.ToolTrackMyPackage
	ToolCount               = model.ToolCount
)

type LimitError = model.LimitError

type (
	EventKind   = model.EventKind
	FailureKind = model.FailureKind
)

const (
	EventText       = model.EventText
	EventToolResult = model.EventToolResult
	EventFinished   = model.EventFinished
	EventError      = model.EventError
)

const (
	FailureNoOutput    = model.FailureNoOutput
	FailureInterrupted = model.FailureInterrupted
)

var (
	ErrInvalidTopic        = model.ErrInvalidTopic
	ErrMessageRequired     = model.ErrMessageRequired
	ErrSessionNotFound     = model.ErrSessionNotFound
	ErrSessionCreate       = model.ErrSessionCreate
	ErrTurnInProgress      = model.ErrTurnInProgress
	ErrTurnNotFound        = model.ErrTurnNotFound
	ErrCursorAhead         = model.ErrCursorAhead
	ErrOuterTx             = model.ErrOuterTx
	ErrTooManyTurns        = model.ErrTooManyTurns
	ErrRateLimited         = model.ErrRateLimited
	ErrShuttingDown        = model.ErrShuttingDown
	ErrIdempotencyMismatch = model.ErrIdempotencyMismatch
)
