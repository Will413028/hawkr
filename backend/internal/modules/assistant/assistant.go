package assistant

import (
	"context"
	"embed"
	"io/fs"
	"iter"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/adksession"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/buyeragent"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/feature"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/history"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/retention"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/turn"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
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

type BuyerErasable = buyer.BuyerErasable

type ExpiredChatCursor = retention.ExpiredCursor

const PurgePageSize = retention.PageSize

type Retention struct{ svc *retention.Service }

func (r *Retention) OnBuyerErasable(ctx context.Context, e BuyerErasable) error {
	return r.svc.EnqueueErase(ctx, e.BuyerID)
}

func (r *Retention) Erase(ctx context.Context, buyerID ids.BuyerID) error {
	return r.svc.Erase(ctx, buyerID)
}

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
	required.Deps("assistant.New", map[string]bool{"DB": d.DB == nil, "Buyers": d.Buyers == nil, "Orders": d.Orders == nil, "Sellers": d.Sellers == nil, "LLM": d.LLM.LLM() == nil, "Logger": d.Logger == nil})
	return newModule(portsOf(d))
}

func newModule(d ports) *Module {
	sessions := adksession.New(d.DB, openBuyerGuard(d.Buyers))
	if d.Now == nil {
		d.Now = time.Now //nolint:forbidigo // assigns the clock dependency without calling it
	}
	return &Module{
		feature:  feature.New(feature.Deps{}),
		sessions: sessions,
		turns:    turn.New(turn.Config{Sessions: sessions, Model: d.LLM.LLM(), Orders: d.Orders, Now: d.Now, Logger: d.Logger}),
	}
}

func openBuyerGuard(buyers buyerGuard) adksession.Guard {
	return func(ctx context.Context, userID string) error {
		buyerID, err := ids.Parse[ids.BuyerID](userID)
		if err != nil {
			return err
		}
		return buyers.RequireNotClosed(ctx, buyerID)
	}
}

func (m *Module) Shutdown(ctx context.Context) error { return m.turns.Shutdown(ctx) }

func (m *Module) SubmitTurn(ctx context.Context, in SubmitTurnInput) (TurnRef, error) {
	return m.turns.Submit(ctx, in)
}

func (m *Module) WatchTurn(ctx context.Context, buyerID ids.BuyerID, turnID, cursor string) (iter.Seq2[TurnEvent, error], error) {
	return m.turns.Watch(ctx, buyerID, turnID, cursor)
}

func (m *Module) AbortTurn(buyerID ids.BuyerID, turnID string) { m.turns.Abort(buyerID, turnID) }

func (m *Module) LatestSession(ctx context.Context, buyerID ids.BuyerID) (History, error) {
	return history.Latest(ctx, m.sessions, buyerID)
}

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
