package procurement

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"reflect"
	"time"

	"github.com/riverqueue/river"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/candidate"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/conversation"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/extract"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/quote"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/refimage"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/resolver"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/retention"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/rfq"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/run"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/search"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/sellerside"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/snapshot"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/turn"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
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

const Schema = "procurement"

type BuyerDeleted = buyer.BuyerDeleted

type SellerStores interface {
	ExposableStores(ctx context.Context, storeIDs []int64) ([]seller.ExposableStore, error)
	StoresBlockingBuyer(ctx context.Context, buyerID int64, storeIDs []int64) (map[int64]bool, error)
}

type SellerModule interface {
	SellerStores
	SellerStoreGuard
}

type Deps struct {
	DB     *db.DB
	Now    func() time.Time
	Logger *slog.Logger

	Sellers SellerStores

	Search ProductSearcher

	Jobs JobQueue

	Enqueuer jobs.Enqueuer

	Executors map[string]Executor

	LLM llm.Model

	Taxonomy TaxonomyReader

	Entitlements EntitlementReader

	Limits run.Limits

	Orders OrderModule
	Buyers BuyerGuard

	Stores SellerStoreGuard

	Events *events.Bus

	Media MediaAssets

	Parties preservation.PartyAccounts
}

type MediaAssets = refimage.Media

type BuyerGuard interface {
	quote.Buyers
	turn.Buyers
}

type OrderModule interface {
	quote.Orders
	retention.Orders
}

const AcceptanceSweepPageSize = retention.SweepPageSize

type SellerStoreGuard interface {
	sellerside.Stores
	quote.Stores
}

type EntitlementReader interface {
	Entitlement(ctx context.Context, buyerID int64) (buyer.Entitlement, error)
}

type quotaOf struct{ r EntitlementReader }

func (q quotaOf) TurnQuota(ctx context.Context, buyerID int64) (turn.Quota, error) {
	e, err := q.r.Entitlement(ctx, buyerID)
	if err != nil {
		return turn.Quota{}, err
	}
	return turn.Quota{Limit: e.MonthlyAnswerLimit, PeriodStart: e.PeriodStart, PeriodEnd: e.PeriodEnd}, nil
}

type noQuota struct{}

func (noQuota) TurnQuota(context.Context, int64) (turn.Quota, error) {
	return turn.Quota{}, errors.New("procurement：SubmitTurn 需要 Deps.Entitlements")
}

type noBuyers struct{}

func (noBuyers) LockNotClosed(context.Context, int64) error {
	return errors.New("procurement：SubmitTurn 需要 Deps.Buyers")
}

func asOpenBuyer[T any](ctx context.Context, m *Module, buyerID int64, fn func(context.Context) (T, error)) (T, error) {
	var out T
	err := m.db.InTx(ctx, func(ctx context.Context) error {
		if err := m.buyers.LockNotClosed(ctx, buyerID); err != nil {
			return err
		}
		var err error
		out, err = fn(ctx)
		return err
	})
	return out, err
}

type ProductSearcher = candidate.Searcher

type (
	SearchQuery = candidate.Query

	SearchPage = candidate.Page

	SearchCursor = candidate.Cursor

	SearchHit = candidate.Hit
)

type TaxonomyReader = resolver.TaxonomyReader

type TaxonomyNode = resolver.Node

type JobQueue = run.JobQueue

type Executor = run.Executor

type Module struct {
	retention  *retention.Service
	reconciler run.Reconciler
	purger     run.Purger
	dispatcher run.Dispatcher
	submitter  run.Submitter
	turns      turn.Submitter
	canceller  run.Canceller
	hub        *run.Hub
	watcher    run.Watcher
	searcher   search.Starter
	selector   search.Selector
	resumer    turn.Resumer
	direct     turn.Direct
	snapshots  snapshot.Reader
	convs      conversation.Service
	candidates search.Reader
	rfq        rfq.Service
	quotes     quote.Service
	sellers    sellerside.Service

	db     *db.DB
	buyers turn.Buyers
}

func New(d Deps) *Module {
	switch {
	case d.DB == nil:
		panic("procurement.New：Deps.DB 必填")
	case d.Now == nil:
		panic("procurement.New：Deps.Now 必填")
	case d.Logger == nil:
		panic("procurement.New：Deps.Logger 必填")
	case d.Events == nil:
		panic("procurement.New：Deps.Events 必填")
	case d.Media == nil:
		panic("procurement.New：Deps.Media 必填")
	}
	ledger := run.Ledger{DB: d.DB, Now: d.Now}
	var rs *resolver.Resolver
	if d.Taxonomy != nil {
		rs = resolver.New(d.Taxonomy, resolver.EmbeddedSynonyms(), d.Now)
	}
	hub := run.NewHub(d.DB, run.MaxSubscriptions, d.Logger)
	var quota turn.QuotaSource = noQuota{}
	if d.Entitlements != nil {
		quota = quotaOf{d.Entitlements}
	}
	var buyers turn.Buyers = noBuyers{}
	if !isNil(d.Buyers) {
		buyers = d.Buyers
	}
	m := &Module{
		dispatcher: run.Dispatcher{DB: d.DB, Ledger: ledger, Executors: executors(d, ledger, rs), Logger: d.Logger},
		submitter:  run.Submitter{DB: d.DB, Ledger: ledger, Jobs: d.Jobs, Limits: d.Limits},
		canceller:  run.Canceller{DB: d.DB, Ledger: ledger, Jobs: d.Jobs},
		hub:        hub,
		watcher:    run.Watcher{DB: d.DB, Hub: hub, Window: WatchWindow},
		retention:  retention.New(retention.Deps{DB: d.DB, Media: d.Media, Jobs: d.Enqueuer, Orders: d.Orders, Canceller: run.Canceller{DB: d.DB, Ledger: ledger, Jobs: d.Jobs}, Logger: d.Logger, Now: d.Now, Parties: d.Parties}),
		reconciler: run.Reconciler{DB: d.DB, Ledger: ledger, Logger: d.Logger},
		purger:     run.Purger{DB: d.DB, Ledger: ledger, Parties: d.Parties},
	}
	m.db, m.buyers = d.DB, buyers
	m.turns = turn.Submitter{Submitter: m.submitter, Quota: quota, Buyers: buyers}
	m.searcher = search.Starter{Submitter: m.submitter}
	m.selector = search.Selector{DB: d.DB, Now: d.Now}
	m.resumer = turn.Resumer{Submitter: m.submitter}
	m.direct = turn.Direct{DB: d.DB, Now: d.Now, Media: d.Media}
	if rs != nil {
		m.direct.Resolver = rs
	}
	m.snapshots = snapshot.Reader{DB: d.DB, Ledger: ledger}
	m.convs = conversation.Service{DB: d.DB, Now: d.Now, Retention: m.retention}
	m.candidates = search.Reader{DB: d.DB}
	m.rfq = rfq.Service{DB: d.DB, Now: d.Now, Events: d.Events}
	if !isNil(d.Sellers) {
		m.rfq.Blocks, m.rfq.Open = blockingStores{d.Sellers}, openStores{d.Sellers}
	}
	m.quotes = quote.Service{DB: d.DB, Now: d.Now, Buyers: d.Buyers, Stores: d.Stores, Orders: d.Orders}
	m.sellers = sellerside.Service{DB: d.DB, Now: d.Now, Stores: d.Stores}
	return m
}

func isNil(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	if k := rv.Kind(); k == reflect.Pointer || k == reflect.Map || k == reflect.Slice || k == reflect.Func || k == reflect.Interface || k == reflect.Chan {
		return rv.IsNil()
	}
	return false
}

func executors(d Deps, ledger run.Ledger, rs *resolver.Resolver) map[string]Executor {
	hasLLM := d.LLM.LLM() != nil
	switch {
	case hasLLM && d.Taxonomy == nil:
		panic("procurement.New：Deps.LLM 要與 Deps.Taxonomy 一起給")
	case d.Search != nil && isNil(d.Sellers):
		panic("procurement.New：Deps.Search 要與 Deps.Sellers 一起給")
	case d.Search != nil && d.Taxonomy == nil:
		panic("procurement.New：Deps.Search 要與 Deps.Taxonomy 一起給")
	case d.Taxonomy == nil:
		return d.Executors
	}
	out := make(map[string]Executor, len(d.Executors)+3)
	for k, v := range d.Executors {
		out[k] = v
	}
	if _, ok := out[run.RunTypeTurn]; !ok && hasLLM {
		shape := extract.ShapeSchema
		if d.LLM.Enabled() {
			var err error
			if shape, err = extract.ShapeFor(d.LLM.Provider()); err != nil {
				panic(fmt.Sprintf("procurement.New：%v", err))
			}
		}
		out[run.RunTypeTurn] = turn.Executor{
			DB: d.DB, Ledger: ledger, Extractor: extract.New(d.LLM.LLM(), d.LLM.Name(), shape),
			Resolver: rs, Now: d.Now, Logger: d.Logger,
		}
	}
	if _, ok := out[run.RunTypeResume]; !ok {
		out[run.RunTypeResume] = turn.AnswerExecutor{DB: d.DB, Ledger: ledger, Resolver: rs, Now: d.Now, Logger: d.Logger}
	}
	if _, ok := out[run.RunTypeCandidateSearch]; !ok && d.Search != nil {
		out[run.RunTypeCandidateSearch] = search.Executor{
			DB: d.DB, Ledger: ledger, Searcher: d.Search, Open: openStores{d.Sellers}, Blocks: blockingStores{d.Sellers},
			Resolver: rs, Now: d.Now, Logger: d.Logger,
		}
	}
	return out
}

func (m *Module) AddWorkers(workers *river.Workers) {
	m.dispatcher.AddWorker(workers)
	run.AddWorkers(workers, m.reconciler, m.purger)
	m.retention.AddWorkers(workers)
}

func (m *Module) RunHub(ctx context.Context) error { return m.hub.Run(ctx) }

func (m *Module) PeriodicJobs() []*river.PeriodicJob {
	return append(run.PeriodicJobs(), retention.PeriodicJobs()...)
}

func (m *Module) OnBuyerDeleted(ctx context.Context, e BuyerDeleted) error {
	return m.retention.StopBuyer(ctx, e.BuyerID)
}

func (m *Module) OnBuyerErasable(ctx context.Context, e buyer.BuyerErasable) error {
	return m.retention.EnqueueErase(ctx, e.BuyerID)
}

func (m *Module) OnOrderCancelled(ctx context.Context, e ordering.OrderCancelled) error {
	return m.quotes.OnOrderCancelled(ctx, e)
}

func (m *Module) OnOrderPersonalDataCleared(ctx context.Context, e ordering.OrderPersonalDataCleared) error {
	return m.retention.OnOrderPersonalDataCleared(ctx, e.QuoteAcceptanceID)
}

type openStores struct{ sellers SellerStores }

var _ candidate.OpenStores = openStores{}

func (o openStores) OpenStoreIDs(ctx context.Context, storeIDs []int64) (map[int64]struct{}, error) {
	out := make(map[int64]struct{}, len(storeIDs))
	for start := 0; start < len(storeIDs); start += seller.MaxBatchSize {
		end := min(start+seller.MaxBatchSize, len(storeIDs))
		rows, err := o.sellers.ExposableStores(ctx, storeIDs[start:end])
		if err != nil {
			return nil, fmt.Errorf("procurement：讀可曝光的店家：%w", err)
		}
		for _, r := range rows {
			out[r.StoreID] = struct{}{}
		}
	}
	return out, nil
}

type blockingStores struct{ sellers SellerStores }

var _ candidate.BlockedStores = blockingStores{}

func (b blockingStores) StoreIDsBlockingBuyer(ctx context.Context, buyerID int64, storeIDs []int64) (map[int64]struct{}, error) {
	out := make(map[int64]struct{})
	for start := 0; start < len(storeIDs); start += seller.MaxBatchSize {
		end := min(start+seller.MaxBatchSize, len(storeIDs))
		blocked, err := b.sellers.StoresBlockingBuyer(ctx, buyerID, storeIDs[start:end])
		if err != nil {
			return nil, fmt.Errorf("procurement：讀封鎖這位買家的店家：%w", err)
		}
		for id, isBlocked := range blocked {
			if isBlocked {
				out[id] = struct{}{}
			}
		}
	}
	return out, nil
}

type StartCandidateSearchInput = search.StartInput

type CandidateSearchStarted = search.Started

func (m *Module) StartCandidateSearch(ctx context.Context, in StartCandidateSearchInput) (CandidateSearchStarted, error) {
	return asOpenBuyer(ctx, m, in.BuyerID, func(ctx context.Context) (CandidateSearchStarted, error) { return m.searcher.Start(ctx, in) })
}

type ToggleSelectionInput = search.SelectInput

func (m *Module) ToggleSelection(ctx context.Context, in ToggleSelectionInput) error {
	_, err := asOpenBuyer(ctx, m, in.BuyerID, func(ctx context.Context) (struct{}, error) { return struct{}{}, m.selector.Select(ctx, in) })
	return err
}

type SubmitAnswerInput = turn.AnswerSlotInput

type (
	ReferenceImageInput = turn.ReferenceImageInput
	ReferenceImage      = model.ReferenceImage
)

func (m *Module) ReferenceImages(ctx context.Context, buyerID int64, ids []uuid.UUID) ([]ReferenceImage, error) {
	return m.direct.ReferenceImages(ctx, buyerID, ids)
}

type RewindInput = turn.RewindInput

func (m *Module) SubmitAnswer(ctx context.Context, in SubmitAnswerInput) ([]byte, error) {
	return asOpenBuyer(ctx, m, in.BuyerID, func(ctx context.Context) ([]byte, error) { return m.direct.Answer(ctx, in) })
}

func (m *Module) Rewind(ctx context.Context, in RewindInput) ([]byte, error) {
	return asOpenBuyer(ctx, m, in.BuyerID, func(ctx context.Context) ([]byte, error) { return m.direct.Rewind(ctx, in) })
}

type ResumeRunInput = turn.ResumeInput

type ResumeRunResult = turn.Resumed

func (m *Module) ResumeRun(ctx context.Context, in ResumeRunInput) (ResumeRunResult, error) {
	return asOpenBuyer(ctx, m, in.BuyerID, func(ctx context.Context) (ResumeRunResult, error) { return m.resumer.Resume(ctx, in) })
}

type (
	RuntimeSnapshot     = model.RuntimeSnapshot
	ConversationMessage = model.ConversationMessage
	RecordedField       = model.RecordedField
	RunSummary          = model.RunSummary
	OpenConfirmation    = model.OpenConfirmation
	ClarifyQuestion     = model.ClarifyQuestion
	QuestionOption      = model.QuestionOption
	PublishedRfq        = model.PublishedRfq

	SlotKey = model.SlotKey
)

func (m *Module) GetRuntimeSnapshot(ctx context.Context, buyerID int64, conversationID uuid.UUID) (RuntimeSnapshot, error) {
	return m.snapshots.Get(ctx, buyerID, conversationID)
}

const WatchWindow = 100 * time.Second

type SubmitTurnInput = turn.SubmitInput

type TurnSubmitted = turn.Submitted

func (m *Module) SubmitTurn(ctx context.Context, in SubmitTurnInput) (TurnSubmitted, error) {
	return m.turns.Submit(ctx, in)
}

const (
	CancelDispositionRequested        = run.DispositionRequested
	CancelDispositionAlreadyCancelled = run.DispositionAlreadyCancelled
	CancelDispositionAlreadyTerminal  = run.DispositionAlreadyTerminal
)

type CancelRunOutcome = run.CancelOutcome

func (m *Module) CancelRun(ctx context.Context, buyerID int64, runID uuid.UUID) (CancelRunOutcome, error) {
	return m.canceller.Cancel(ctx, buyerID, runID)
}

type RunEvent struct {
	Cursor     string
	Payload    []byte
	OccurredAt time.Time
}

func (m *Module) WatchRun(ctx context.Context, buyerID int64, runID uuid.UUID, cursor string, send func(RunEvent) error) error {
	return m.watcher.Watch(ctx, buyerID, runID, cursor, func(e run.Event) error {
		return send(RunEvent{Cursor: run.Cursor(e.Seq), Payload: e.Payload, OccurredAt: e.OccurredAt})
	})
}

type (
	RequestSnapshot      = model.RequestSnapshot
	RequirementSlots     = model.RequirementSlots
	DeliveryArea         = model.DeliveryArea
	ItemResolution       = model.ItemResolution
	ConversationSummary  = model.ConversationSummary
	ConversationPage     = model.ConversationPage
	ConversationMessages = model.ConversationMessages
	CandidateSearch      = model.CandidateSearch
	Candidate            = model.Candidate
	MatchedFact          = model.MatchedFact
	UnverifiableFact     = model.UnverifiableFact
)

const MaxConversationTitleRunes = conversation.MaxTitleRunes

func (m *Module) GetSnapshot(ctx context.Context, buyerID int64, requestID uuid.UUID) (RequestSnapshot, error) {
	return m.snapshots.GetByRequest(ctx, buyerID, requestID)
}

func (m *Module) GetConversationMessages(ctx context.Context, buyerID int64, conversationID uuid.UUID) (ConversationMessages, error) {
	return m.snapshots.Messages(ctx, buyerID, conversationID)
}

func (m *Module) ListConversations(ctx context.Context, buyerID int64, pageSize int32, pageToken string) (ConversationPage, error) {
	return m.convs.List(ctx, buyerID, pageSize, pageToken)
}

func (m *Module) RenameConversation(ctx context.Context, buyerID int64, conversationID uuid.UUID, title string) error {
	return m.convs.Rename(ctx, buyerID, conversationID, title)
}

func (m *Module) DeleteConversation(ctx context.Context, buyerID int64, conversationID uuid.UUID) error {
	return m.convs.Delete(ctx, buyerID, conversationID)
}

func (m *Module) GetCandidateSearch(ctx context.Context, buyerID int64, requestID, runID uuid.UUID, locale uitext.Locale) (CandidateSearch, error) {
	return m.candidates.Get(ctx, buyerID, requestID, runID, locale)
}

type (
	RfqPublished = model.RfqPublished

	RfqInvite = model.RfqInvite

	PriceQuote = model.PriceQuote
	QuoteTotal = model.QuoteTotal

	SellerFacing       = model.SellerFacing
	PublicationPreview = model.PublicationPreview
	Publication        = model.Publication
)

const MaxBuyerNoteRunes = rfq.MaxBuyerNoteRunes

type (
	PreviewRfqPriceInput       = rfq.PriceInput
	PreviewRfqPublicationInput = rfq.PreviewPublicationInput
	ExecuteRfqPublicationInput = rfq.ExecuteInput
)

func BuyerCurrency() string { return model.BuyerCurrency() }

func (m *Module) PreviewRfqPrice(ctx context.Context, in PreviewRfqPriceInput) (PriceQuote, error) {
	return m.rfq.PreviewPrice(ctx, in)
}

func (m *Module) PreviewRfqPublication(ctx context.Context, in PreviewRfqPublicationInput) (PublicationPreview, error) {
	return asOpenBuyer(ctx, m, in.BuyerID, func(ctx context.Context) (PublicationPreview, error) { return m.rfq.PreviewPublication(ctx, in) })
}

func (m *Module) ExecuteRfqPublication(ctx context.Context, in ExecuteRfqPublicationInput) (Publication, error) {
	return asOpenBuyer(ctx, m, in.BuyerID, func(ctx context.Context) (Publication, error) { return m.rfq.ExecutePublication(ctx, in) })
}

type (
	SellerResponse     = model.BuyerSellerResponse
	SellerQuote        = model.SellerQuote
	SellerResponsePage = model.SellerResponsePage

	ShortlistEntry  = model.ShortlistEntry
	QuoteCheckout   = model.QuoteCheckout
	QuoteAcceptance = model.Acceptance

	ListSellerResponsesInput  = quote.ListInput
	AcceptSellerQuoteInput    = quote.AcceptInput
	PreviewQuoteCheckoutInput = quote.CheckoutInput
)

const (
	ResponseActive              = model.ResponseActive
	ResponseSuperseded          = model.ResponseSuperseded
	ResponseWithdrawn           = model.ResponseWithdrawn
	ResponseExpired             = model.ResponseExpired
	AcceptabilityAcceptable     = model.AcceptabilityAcceptable
	AcceptabilityExpired        = model.AcceptabilityExpired
	AcceptabilityWithdrawn      = model.AcceptabilityWithdrawn
	AcceptabilitySuperseded     = model.AcceptabilitySuperseded
	AcceptabilityIneligible     = model.AcceptabilityIneligible
	AcceptabilityRequestChanged = model.AcceptabilityRequestChanged
)

const (
	DefaultSellerResponsePageSize = quote.DefaultPageSize
	MaxSellerResponsePageSize     = quote.MaxPageSize
)

func (m *Module) ListSellerResponses(ctx context.Context, in ListSellerResponsesInput) (SellerResponsePage, error) {
	return m.quotes.List(ctx, in)
}

func (m *Module) PutShortlistEntry(ctx context.Context, buyerID int64, requestID, sellerResponseID uuid.UUID, version int32) (ShortlistEntry, error) {
	return asOpenBuyer(ctx, m, buyerID, func(ctx context.Context) (ShortlistEntry, error) {
		return m.quotes.PutShortlist(ctx, buyerID, requestID, sellerResponseID, version)
	})
}

func (m *Module) DeleteShortlistEntry(ctx context.Context, buyerID int64, requestID, sellerResponseID uuid.UUID, version int32) (ShortlistEntry, error) {
	return asOpenBuyer(ctx, m, buyerID, func(ctx context.Context) (ShortlistEntry, error) {
		return m.quotes.DeleteShortlist(ctx, buyerID, requestID, sellerResponseID, version)
	})
}

func (m *Module) PreviewQuoteCheckout(ctx context.Context, in PreviewQuoteCheckoutInput) (QuoteCheckout, error) {
	return m.quotes.PreviewCheckout(ctx, in)
}

func (m *Module) AcceptSellerQuote(ctx context.Context, in AcceptSellerQuoteInput) (QuoteAcceptance, error) {
	return m.quotes.Accept(ctx, in)
}

type (
	SellerPublicationSummary = model.SellerPublicationSummary
	SellerAcceptance         = model.SellerAcceptance
	SellerPublicationItem    = model.SellerPublicationItem
	SellerPublicationPage    = model.SellerPublicationPage
	SellerPublicationDetail  = model.SellerPublicationDetail

	SellerQuoteInput      = model.QuoteInput
	SellerResponseVersion = model.SellerResponseVersion
	SellerResponseClosure = model.ResponseClosure

	SubmitSellerResponseInput = sellerside.SubmitInput
)

const RequiredSellerCapability = sellerside.RequiredCapability

const (
	DefaultSellerPublicationPageSize = sellerside.DefaultPageSize
	MaxSellerPublicationPageSize     = sellerside.MaxPageSize
	MaxSpecNoteRunes                 = model.MaxSpecNoteRunes
	MaxReasonCodeRunes               = model.MaxReasonCodeRunes
)

func (m *Module) ListSellerPublications(ctx context.Context, storeID int64, pageSize int32, pageToken string) (SellerPublicationPage, error) {
	return m.sellers.List(ctx, storeID, pageSize, pageToken)
}

func (m *Module) GetSellerPublication(ctx context.Context, storeID int64, publicationID uuid.UUID) (SellerPublicationDetail, error) {
	return m.sellers.Get(ctx, storeID, publicationID)
}

func (m *Module) SubmitSellerResponse(ctx context.Context, in SubmitSellerResponseInput) (SellerResponseVersion, error) {
	return m.sellers.Submit(ctx, in)
}

func (m *Module) WithdrawSellerResponse(ctx context.Context, storeID int64, publicationID, sellerResponseID uuid.UUID, expectedVersion, reasonCode string) (SellerResponseClosure, error) {
	return m.sellers.Withdraw(ctx, storeID, publicationID, sellerResponseID, expectedVersion, reasonCode)
}

func (m *Module) DeclineRfqPublication(ctx context.Context, storeID int64, publicationID uuid.UUID, reasonCode string) (SellerResponseClosure, error) {
	return m.sellers.Decline(ctx, storeID, publicationID, reasonCode)
}
