package turn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/refimage"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/reply"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/slots"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const sourceRewind = "REWIND"

type Direct struct {
	DB *db.DB

	Resolver Resolver
	Now      func() time.Time
	Media    refimage.Media
}

type commandKey struct {
	request  ids.ProcurementRequestID
	source   string
	message  string
	expected ids.RequestRevisionID
	slot     model.SlotKey
}

type directState struct {
	prior     priorState
	active    store.ProcurementRequestRevision
	revisions []store.ProcurementRequestRevision
}

type command struct {
	buyer           ids.BuyerID
	request         ids.ProcurementRequestID
	clientRequestID uuid.UUID
	expected        ids.RequestRevisionID
	key             commandKey
	history         bool
	images          *[]ReferenceImageInput
	compute         func(context.Context, *store.Queries, directState) (decision, ids.RequestRevisionID, error)
	imageCount      int
}

func errReplayMismatch() error {
	return apperr.DeveloperOnly(apperr.KindInvalidInput, "client_request_id was already used with different content").On("client_request_id")
}

func (d Direct) Answer(ctx context.Context, in AnswerSlotInput) ([]byte, error) {
	plan, err := planAnswer(in)
	if err != nil {
		return nil, err
	}
	c := command{
		buyer: in.BuyerID, request: in.RequestID, clientRequestID: in.ClientRequestID, expected: in.ExpectedRevisionID,
		key:    commandKey{request: in.RequestID, source: sourceAnswer, message: plan.message, expected: in.ExpectedRevisionID, slot: plan.slot},
		images: in.ReferenceImages,
	}
	if plan.message == "" && in.ReferenceImages != nil {
		c.imageCount = len(*in.ReferenceImages)
	}
	if out, ok, err := d.replay(ctx, store.New(d.DB.Conn(ctx)), c); err != nil || ok {
		return out, err
	}
	var res *slots.Resolution
	if plan.slot == slots.Item {
		if res, err = d.resolveItem(ctx, plan.text); err != nil {
			return nil, err
		}
	}
	c.compute = func(ctx context.Context, q *store.Queries, st directState) (decision, ids.RequestRevisionID, error) {
		p := plan
		if in.ReferenceImages != nil {
			imageIDs, err := d.attach(ctx, q, in)
			if err != nil {
				return decision{}, ids.RequestRevisionID{}, err
			}
			p.imageIDs = &imageIDs
		}
		dec, err := answerDecision(in.Locale, d.Now(), st.prior, p, res)
		if c.imageCount > 0 {
			dec.buyerMessage = reply.ReferenceImages(in.Locale, c.imageCount)
		}
		return dec, st.active.ID, err
	}
	return d.execute(ctx, c, sourceAnswer, plan.message)
}

func (d Direct) resolveItem(ctx context.Context, text string) (*slots.Resolution, error) {
	if d.Resolver == nil {
		return nil, errors.New("turn：ITEM 回答需要 Direct.Resolver")
	}
	res, err := d.Resolver.Resolve(ctx, text)
	if err != nil {
		return nil, fmt.Errorf("turn：解析品項：%w", err)
	}
	cands := usable(text, res.Matches, d.Now())
	if len(cands) != 1 {
		return nil, apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorItemAmbiguous(uitext.LocaleFrom(ctx))).On(fieldFreeText)
	}
	return cands[0].set.Resolution, nil
}

func (d Direct) Rewind(ctx context.Context, in RewindInput) ([]byte, error) {
	slot, err := rewindSlot(in.Slot)
	if err != nil {
		return nil, err
	}
	c := command{
		buyer: in.BuyerID, request: in.RequestID, clientRequestID: in.ClientRequestID, expected: in.ExpectedRevisionID,
		key:     commandKey{request: in.RequestID, source: sourceRewind, expected: in.ExpectedRevisionID, slot: slot},
		history: true,
	}
	c.compute = func(ctx context.Context, q *store.Queries, st directState) (decision, ids.RequestRevisionID, error) {
		target, err := rewindTarget(uitext.LocaleFrom(ctx), st.revisions, st.active, slot)
		if err != nil {
			return decision{}, ids.RequestRevisionID{}, err
		}
		next := slots.FromRevision(*target)
		return rewindDecision(in.Locale, st.prior, next, slot), target.ID, nil
	}
	return d.execute(ctx, c, sourceRewind, "")
}

func (d Direct) replay(ctx context.Context, q *store.Queries, c command) ([]byte, bool, error) {
	t, err := q.GetTurnByClientRequest(ctx, store.GetTurnByClientRequestParams{BuyerID: c.buyer, ClientRequestID: c.clientRequestID})
	if errors.Is(err, pgx.ErrNoRows) {
		if _, err := q.GetRunByIdempotencyKey(ctx, store.GetRunByIdempotencyKeyParams{BuyerID: c.buyer, ClientRequestID: c.clientRequestID}); err == nil {
			return nil, false, errReplayMismatch()
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return nil, false, fmt.Errorf("turn：讀取重送的 run：%w", err)
		}
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("turn：讀取重送的輪次：%w", err)
	}
	same, err := d.sameCommand(ctx, q, t, c)
	if err != nil {
		return nil, false, err
	}
	if !same {
		return nil, false, errReplayMismatch()
	}
	return t.TurnResult, true, nil
}

func (d Direct) sameCommand(ctx context.Context, q *store.Queries, t store.ProcurementTurn, c command) (bool, error) {
	k := c.key
	if t.RequestID != k.request || t.Source != k.source || !c.sameMessage(t.BuyerMessage) {
		return false, nil
	}
	buyer := c.buyer
	revs, err := q.ListRevisions(ctx, store.ListRevisionsParams{RequestID: t.RequestID, BuyerID: &buyer})
	if err != nil {
		return false, fmt.Errorf("turn：讀取版本：%w", err)
	}
	var result *store.ProcurementRequestRevision
	for i := range revs {
		if revs[i].ID == t.ResultRevisionID {
			result = &revs[i]
		}
	}
	if result == nil {
		return false, fmt.Errorf("turn：輪次 %s 的結果版本不存在", t.ID)
	}
	if result.RevisionNo < 2 || !hasRevision(revs, result.RevisionNo-1, k.expected) {
		return false, nil
	}
	if k.source == sourceAnswer && k.slot == slots.Spec {
		if same, err := sameImages(ctx, q, c.images, revs, k.expected, result.ReferenceImageIds); err != nil || !same {
			return false, err
		}
	}
	return t.CommandSlot != nil && *t.CommandSlot == string(k.slot), nil
}

func hasRevision(revs []store.ProcurementRequestRevision, no int32, id ids.RequestRevisionID) bool {
	for _, r := range revs {
		if r.RevisionNo == no {
			return r.ID == id
		}
	}
	return false
}

func (d Direct) execute(ctx context.Context, c command, source, message string) ([]byte, error) {
	var out []byte
	err := d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(d.DB.Conn(ctx))
		if err := q.LockBuyerSubmits(ctx, c.buyer.UUID()); err != nil {
			return fmt.Errorf("turn：鎖買家的送出：%w", err)
		}
		if stored, ok, err := d.replay(ctx, q, c); err != nil || ok {
			out = stored
			return err
		}
		st, req, conv, err := d.lockState(ctx, q, c)
		if err != nil {
			return err
		}
		dec, parent, err := c.compute(ctx, q, st)
		if err != nil {
			return err
		}
		now := d.Now()
		id := turnIDs{request: c.request, conversation: conv.ID, revision: ids.New[ids.RequestRevisionID](uuid.NewV7), turn: ids.New[ids.TurnID](uuid.NewV7)}
		tr, err := turnResultWire(dec, id, now, ids.AgentInterruptID{})
		if err != nil {
			return err
		}
		result, err := json.Marshal(tr)
		if err != nil {
			return fmt.Errorf("turn：組 turn_result：%w", err)
		}
		written := message
		if dec.buyerMessage != "" {
			written = dec.buyerMessage
		}
		if err := writeTurn(ctx, q, turnWrite{
			ids: id, buyerID: c.buyer, parent: &parent, d: dec, source: source, message: written,
			clientRequestID: c.clientRequestID, fromStatus: req.Status, result: result, commandSlot: c.key.slot, now: now,
		}); err != nil {
			return err
		}
		t, err := q.GetTurnByClientRequest(ctx, store.GetTurnByClientRequestParams{BuyerID: c.buyer, ClientRequestID: c.clientRequestID})
		if err != nil {
			return fmt.Errorf("turn：讀回輪次：%w", err)
		}
		out = t.TurnResult
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (d Direct) lockState(ctx context.Context, q *store.Queries, c command) (directState, store.ProcurementRequest, store.ProcurementConversation, error) {
	buyer := c.buyer
	none := func(err error) (directState, store.ProcurementRequest, store.ProcurementConversation, error) {
		return directState{}, store.ProcurementRequest{}, store.ProcurementConversation{}, err
	}
	if _, err := q.GetRequestForBuyer(ctx, store.GetRequestForBuyerParams{ID: c.request, BuyerID: &buyer}); errors.Is(err, pgx.ErrNoRows) {
		return none(apperr.ForUser(apperr.KindNotFound, proctext.ErrorRequestNotFound(uitext.LocaleFrom(ctx))))
	} else if err != nil {
		return none(fmt.Errorf("turn：讀取需求：%w", err))
	}
	conv, err := q.GetConversationByRequest(ctx, store.GetConversationByRequestParams{RequestID: c.request, BuyerID: c.buyer})
	if errors.Is(err, pgx.ErrNoRows) {
		return none(apperr.ForUser(apperr.KindNotFound, proctext.ErrorRequestConversationNotFound(uitext.LocaleFrom(ctx))))
	}
	if err != nil {
		return none(fmt.Errorf("turn：讀取對話：%w", err))
	}
	active, err := q.LockActiveRevision(ctx, store.LockActiveRevisionParams{RequestID: c.request, BuyerID: &buyer})
	hasActive := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return none(fmt.Errorf("turn：鎖現行版本：%w", err))
	}
	req, err := q.LockRequestForBuyer(ctx, store.LockRequestForBuyerParams{ID: c.request, BuyerID: &buyer})
	if err != nil {
		return none(fmt.Errorf("turn：鎖需求：%w", err))
	}
	if _, err := q.GetOpenInterruptForRequest(ctx, store.GetOpenInterruptForRequestParams{RequestID: c.request, BuyerID: c.buyer}); err == nil {
		return none(apperr.DeveloperOnly(apperr.KindFailedPrecondition, "request has an open interrupt; answer it with ResumeRun").WithReason(apperr.ReasonApprovalPending))
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return none(fmt.Errorf("turn：讀取待回覆的中斷：%w", err))
	}
	if _, err := q.GetInProgressRunForRequest(ctx, store.GetInProgressRunForRequestParams{RequestID: c.request, BuyerID: c.buyer}); err == nil {
		return none(apperr.DeveloperOnly(apperr.KindFailedPrecondition, "request already has a run in progress").WithReason(apperr.ReasonProcurementRunInProgress))
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return none(fmt.Errorf("turn：讀取進行中的 run：%w", err))
	}
	if !hasActive || active.ID != c.expected {
		return none(apperr.DeveloperOnly(apperr.KindVersionConflict, "the request revision changed").WithMetadata("conflictTarget", "request_revision"))
	}
	st := directState{active: active}
	if st.prior, err = loadPrior(ctx, q, req, &active, c.buyer, d.Now()); err != nil {
		return none(err)
	}
	if c.history {
		if st.revisions, err = q.ListRevisions(ctx, store.ListRevisionsParams{RequestID: c.request, BuyerID: &buyer}); err != nil {
			return none(fmt.Errorf("turn：讀取版本：%w", err))
		}
	}
	return st, req, conv, nil
}

func (c command) sameMessage(stored string) bool {
	if c.imageCount == 0 {
		return stored == c.key.message
	}
	return stored == reply.ReferenceImages(uitext.ZhTW, c.imageCount) || stored == reply.ReferenceImages(uitext.EN, c.imageCount)
}
