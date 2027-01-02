package im

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"maps"
	"slices"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/evidence"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/live"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/purge"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/read"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/write"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type EvidenceImageUnavailableError = evidence.EvidenceImageUnavailableError

func EvidenceImageUnavailableText(ctx context.Context) uitext.Message {
	return text.EvidenceImageUnavailable(uitext.LocaleFrom(ctx))
}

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
	DB     *db.DB
	Events *events.Bus
	Jobs   *jobs.Client

	Media  *media.Module
	Buyers *buyer.Module
	Stores *seller.Module
	Orders *ordering.Reader

	NewID func() uuid.UUID

	Now          func() time.Time
	Logger       *slog.Logger
	Preservation *preservation.Module
}

type ports struct {
	DB     *db.DB
	Events *events.Bus
	Jobs   jobs.Enqueuer

	Media   model.Media
	Buyers  write.Buyers
	Stores  write.Stores
	Parties retention.PartyAccounts
	Orders  model.Orders

	NewID func() uuid.UUID

	Now    func() time.Time
	Logger *slog.Logger

	Live         LiveConfig
	Preservation *preservation.Module
}

type LiveConfig = live.Config

type ReportEvidenceFreezeInput struct {
	MessageID  uuid.UUID
	AccountID  ids.AccountID
	CapturedAt time.Time
	Reporter   Party
	Window     int
}

type (
	Party               = model.Party
	PartyKind           = model.PartyKind
	MessageType         = model.MessageType
	Message             = model.Message
	Image               = model.Image
	Preview             = model.Preview
	Conversation        = model.Conversation
	ConversationPage    = model.ConversationPage
	MessagePage         = model.MessagePage
	Cursor              = model.Cursor
	SendInput           = model.SendInput
	PartyRef            = model.PartyRef
	RelayMessage        = model.RelayMessage
	ReportedMessage     = model.ReportedMessage
	ReportedChatMessage = model.ReportedChatMessage
	ContentPreview      = model.ContentPreview

	TakedownContentError = write.TakedownContentError
	EvidenceSnapshot     = evidence.Snapshot
	EvidenceExcerpt      = evidence.Excerpt
	EvidenceContent      = evidence.Content
	EvidenceImage        = evidence.Image
	EvidenceContext      = evidence.Context
	EvidenceRef          = evidence.Ref
	EvidenceFreezeInput  = evidence.FreezeInput
	EvidenceTarget       = evidence.Target
	MessageSent          = model.MessageSent
	Reason               = model.Reason
	PresenceState        = model.PresenceState
	ConversationParties  = model.ConversationParties

	Subscription = live.Subscription
	Event        = live.Event
	EventKind    = live.EventKind
	Ended        = live.Ended
	EndReason    = live.EndReason
)

func BuyerRef(id ids.BuyerID) PartyRef { return model.BuyerRef(id) }

func StoreRef(id ids.StoreID) PartyRef { return model.StoreRef(id) }

const (
	PartyBuyer = model.PartyBuyer
	PartyStore = model.PartyStore

	TypeText  = model.TypeText
	TypeImage = model.TypeImage

	MaxTextRunes    = model.MaxTextRunes
	MaxPreviewRunes = model.MaxPreviewRunes
	DefaultPageSize = model.DefaultPageSize
	MaxPageSize     = model.MaxPageSize

	ReasonSelfMessageNotAllowed = model.ReasonSelfMessageNotAllowed
	ReasonSellerSuspended       = model.ReasonSellerSuspended
	ReasonStoreClosed           = model.ReasonStoreClosed
	ReasonChatBlocked           = model.ReasonChatBlocked
	ReasonReceiverDeleted       = model.ReasonReceiverDeleted
	ReasonModerationRejected    = model.ReasonModerationRejected

	MaxPresenceConversations = model.MaxPresenceConversations

	EventReady    = live.EventReady
	EventMessage  = live.EventMessage
	EventUnread   = live.EventUnread
	EventPeerRead = live.EventPeerRead
	EventResync   = live.EventResync

	EndShutdown        = live.EndShutdown
	EndLostEligibility = live.EndLostEligibility
)

var ErrClosed = live.ErrClosed

type ErasePartyArgs = purge.ErasePartyArgs

func ReasonOf(err error) Reason { return model.ReasonOf(err) }

type Module struct {
	write    *write.Service
	read     *read.Service
	purge    *purge.Service
	evidence *evidence.Service
	hub      *live.Hub
	pool     *db.DB
}

func New(d Deps) *Module {
	required.Deps("im.New", map[string]bool{"DB": d.DB == nil, "Events": d.Events == nil, "Jobs": d.Jobs == nil, "Media": d.Media == nil, "Buyers": d.Buyers == nil, "Stores": d.Stores == nil, "Orders": d.Orders == nil, "NewID": d.NewID == nil, "Now": d.Now == nil, "Preservation": d.Preservation == nil})
	return newModule(portsOf(d))
}

func portsOf(d Deps) ports {
	return ports{
		Preservation: d.Preservation,
		DB:           d.DB, Events: d.Events, Jobs: d.Jobs, Media: d.Media, Buyers: d.Buyers, Stores: d.Stores, Orders: imOrders{d.Orders},
		NewID: d.NewID, Now: d.Now, Logger: d.Logger,
		Parties: retention.PartyAccounts{Buyers: buyer.AccountLookup(d.DB), Stores: seller.AccountLookup(d.DB)},
	}
}

func newModule(d ports) *Module {
	if d.Now == nil || d.NewID == nil {
		panic("im: Now 與 NewID 是必要的")
	}
	if d.Orders == nil || d.Buyers == nil || d.Stores == nil {
		panic("im: Orders、Buyers 與 Stores 是必要的")
	}
	required.Deps("im.newModule", map[string]bool{"Logger": d.Logger == nil})
	rd := read.New(read.Deps{DB: d.DB, Stores: d.Stores})
	lc := d.Live
	if lc.NewID == nil {
		lc.NewID = d.NewID
	}
	if lc.Logger == nil {
		lc.Logger = d.Logger
	}
	ev := evidence.New(d.DB, d.Preservation, d.Media, d.Parties, d.Now, d.NewID)
	return &Module{
		evidence: ev,
		hub:      live.NewHub(rd, live.DBStreams{DB: d.DB}, lc), pool: d.DB,
		write: write.New(write.Deps{
			DB: d.DB, Events: d.Events, Media: d.Media, Buyers: d.Buyers, Stores: d.Stores, Orders: d.Orders,
			NewID: d.NewID, Now: d.Now, Logger: d.Logger,
		}),
		read:  rd,
		purge: purge.New(purge.Deps{Preservation: d.Preservation, DB: d.DB, Jobs: d.Jobs, Media: d.Media, Evidence: ev, Buyers: d.Buyers, Stores: d.Stores, Parties: d.Parties, NewID: d.NewID, Now: d.Now, Logger: d.Logger}),
	}
}

func (m *Module) Send(ctx context.Context, in SendInput) (Message, error) {
	return m.write.Send(ctx, in)
}

func (m *Module) MarkRead(ctx context.Context, conversationID uuid.UUID, p Party, uptoSeq int64) error {
	return m.write.MarkRead(ctx, conversationID, p, uptoSeq)
}

func (m *Module) MarkAllRead(ctx context.Context, p Party) error { return m.write.MarkAllRead(ctx, p) }

func (m *Module) ContentPreviews(ctx context.Context, messageIDs []uuid.UUID) ([]ContentPreview, error) {
	return m.read.ContentPreviews(ctx, messageIDs)
}

func (m *Module) ListConversations(ctx context.Context, p Party, after *Cursor, size int32) (ConversationPage, error) {
	return m.read.ListConversations(ctx, p, after, size)
}

func (m *Module) StoreConversationByBuyer(ctx context.Context, p Party, buyerID ids.BuyerID) (Conversation, error) {
	return m.read.StoreConversationByBuyer(ctx, p, buyerID)
}

func (m *Module) ListMessages(ctx context.Context, conversationID uuid.UUID, p Party, beforeSeq int64, size int32) (MessagePage, error) {
	return m.read.ListMessages(ctx, conversationID, p, beforeSeq, size)
}

func (m *Module) MessagesAfter(ctx context.Context, conversationID uuid.UUID, p Party, afterSeq int64, size int32) (MessagePage, error) {
	return m.read.MessagesAfter(ctx, conversationID, p, afterSeq, size)
}

func (m *Module) UnreadTotal(ctx context.Context, p Party) (int64, error) {
	return m.read.UnreadTotal(ctx, p)
}

func (m *Module) MessageForRelay(ctx context.Context, id uuid.UUID) (RelayMessage, error) {
	return m.read.MessageForRelay(ctx, id)
}

func (m *Module) MessageForReport(ctx context.Context, messageID uuid.UUID, reporter Party, window int) (ReportedMessage, error) {
	return m.read.MessageForReport(ctx, messageID, reporter, window)
}

func (m *Module) LockReportEvidenceTarget(ctx context.Context, in ReportEvidenceFreezeInput) (EvidenceTarget, error) {
	if _, err := m.read.MessageForReport(ctx, in.MessageID, in.Reporter, in.Window); err != nil {
		return EvidenceTarget{}, err
	}
	target, err := m.evidence.LockReportTarget(ctx, in.MessageID)
	if err != nil {
		return EvidenceTarget{}, evidenceFreezeError(err)
	}
	reported, err := m.read.MessageForReport(ctx, in.MessageID, in.Reporter, in.Window)
	if err != nil {
		return EvidenceTarget{}, err
	}
	return target.Capturing(reported, in.AccountID, in.CapturedAt)
}

func (m *Module) FreezeReportEvidence(ctx context.Context, target EvidenceTarget, caseID ids.CaseID) (EvidenceSnapshot, error) {
	return m.evidence.FreezeReport(ctx, target, caseID)
}

func (m *Module) Subscribe(ctx context.Context, p Party, cursors map[uuid.UUID]int64) (*Subscription, error) {
	return m.hub.Subscribe(ctx, p, cursors)
}

func (m *Module) Run(ctx context.Context) error {
	return m.hub.Run(ctx, live.DialPG(m.pool.Pool().Config().ConnConfig))
}

func (m *Module) Presence(ctx context.Context, p Party, conversationIDs []uuid.UUID) ([]PresenceState, error) {
	return m.read.Presence(ctx, p, conversationIDs)
}

func (m *Module) ConversationParties(ctx context.Context, conversationID uuid.UUID) (ConversationParties, error) {
	return m.read.ConversationParties(ctx, conversationID)
}

func (m *Module) MessageParties(ctx context.Context, messageID uuid.UUID) (ConversationParties, error) {
	return m.read.MessageParties(ctx, messageID)
}

func (m *Module) OnBuyerDeleted(ctx context.Context, e buyer.BuyerDeleted) error {
	return m.purge.EnqueueHide(ctx, e.BuyerID)
}

func (m *Module) OnBuyerErasable(ctx context.Context, e buyer.BuyerErasable) error {
	return m.purge.EnqueueErase(ctx, BuyerRef(e.BuyerID))
}

func (m *Module) HideBuyerMessages(ctx context.Context, buyerID ids.BuyerID) error {
	return m.purge.Hide(ctx, buyerID)
}

func (m *Module) OnStoreRetired(ctx context.Context, e seller.StoreRetired) error {
	return m.purge.EnqueueErase(ctx, StoreRef(e.StoreID))
}

func (m *Module) ErasePartyMessages(ctx context.Context, kind PartyKind, id uuid.UUID) error {
	party, err := purge.ParseParty(kind, id)
	if err != nil {
		return err
	}
	return m.purge.Erase(ctx, party)
}

func (m *Module) SweepErase(ctx context.Context) (int, error) { return m.purge.Sweep(ctx) }

func (m *Module) SweepHidden(ctx context.Context) (int, error) { return m.purge.SweepHide(ctx) }

func (m *Module) AddWorkers(workers *river.Workers) {
	purge.AddWorkers(workers, m.purge)
	evidence.AddWorkers(workers, m.evidence)
	live.AddWorkers(workers, live.DBStreams{DB: m.pool})
}

func (m *Module) PeriodicJobs() []*river.PeriodicJob {
	return slices.Concat(purge.PeriodicJobs(), live.PeriodicJobs(), evidence.PeriodicJobs())
}

func (m *Module) ApplyTakedown(ctx context.Context, takedown contentaction.Takedown) (map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef, error) {
	refs := make(map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef, len(takedown.EvidenceSnapshots))
	maps.Copy(refs, takedown.EvidenceSnapshots)
	takedown.EvidenceSnapshots = refs
	if err := m.applyTakedown(ctx, takedown); err != nil {
		return nil, err
	}
	return refs, nil
}

func (m *Module) applyTakedown(ctx context.Context, takedown contentaction.Takedown) error {
	var refs []evidence.Ref
	for _, c := range takedown.Contents {
		if c.Kind != contentkind.ChatMessage {
			continue
		}
		if _, referenced := takedown.EvidenceSnapshots[c]; !referenced {
			refs = append(refs, evidence.Ref{Kind: c.Kind, ID: c.ID})
		}
	}
	if err := m.write.TakedownCreated(ctx, takedown); err != nil {
		return err
	}
	if !takedown.BuyerID.IsZero() {
		return nil
	}
	for ref, evidenceRef := range takedown.EvidenceSnapshots {
		if evidenceRef.OwnerKind == contentkind.EvidenceOwnerIM && ref.Kind == contentkind.ChatMessage {
			if err := m.evidence.HoldEvidenceSnapshot(ctx, evidenceRef.SnapshotID, "MEASURE", takedown.MeasureID.UUID()); err != nil {
				return err
			}
		}
	}
	if len(refs) == 0 {
		return nil
	}
	rows, err := m.evidence.Freeze(ctx, evidence.FreezeInput{CaptureID: takedown.MeasureID.UUID(), Holder: preservation.Holder{Kind: preservation.HolderMeasure, ID: takedown.MeasureID.UUID()}, AccountID: takedown.AccountID, CapturedAt: takedown.OccurredAt, Refs: refs})
	if err != nil {
		return evidenceFreezeError(err)
	}
	for _, row := range rows {
		ref := contentkind.ContentRef{Kind: contentkind.Kind(row.Kind), ID: row.ContentID}
		takedown.EvidenceSnapshots[ref] = contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerIM, SnapshotID: row.ID}
	}
	return nil
}

func (m *Module) FreezeEvidence(ctx context.Context, in EvidenceFreezeInput) error {
	_, err := m.evidence.Freeze(ctx, in)
	return evidenceFreezeError(err)
}

func (m *Module) FreezeEvidenceSnapshots(ctx context.Context, in EvidenceFreezeInput) ([]EvidenceSnapshot, error) {
	rows, err := m.evidence.Freeze(ctx, in)
	return rows, evidenceFreezeError(err)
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

func (m *Module) ReleaseTakedown(ctx context.Context, release contentaction.Release) error {
	if err := m.write.TakedownRevoked(ctx, release); err != nil {
		return err
	}
	return nil
}

func evidenceFreezeError(err error) error {
	if errors.Is(err, evidence.ErrReportTargetNotFound) {
		return apperr.ForUser(apperr.KindNotFound, text.HideMessageNotFound())
	}
	return err
}
