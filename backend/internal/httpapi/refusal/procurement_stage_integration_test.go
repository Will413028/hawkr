//go:build integration

package refusal_test

import (
	"context"
	"fmt"
	"testing"
	"uuid"

	"google.golang.org/protobuf/proto"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type stageIDs struct {
	request, revision, conversation, set, candidate, run   string
	approval, approvalVersion, hash, publication, response string
	responseVersion, interrupt, option, image, staged      string
}

type stage struct {
	stageIDs
	buyer  actor
	seller actor
	item   string
}

func (w *world) stage(t *testing.T, buyer actor) *stage {
	t.Helper()
	seller := w.merchant(t)
	s := &stage{buyer: buyer, seller: seller, item: "帆布袋" + nonce()}
	s.request, s.revision, s.conversation = newUUID(), newUUID(), newUUID()
	s.set, s.candidate, s.run = newUUID(), newUUID(), newUUID()
	w.exec(t, `INSERT INTO procurement.requests (id, buyer_id, status, created_at, updated_at) VALUES ($1, $2, 'REQUIREMENT_READY', now(), now())`, s.request, buyer.buyer)
	w.exec(t, `INSERT INTO procurement.conversations (id, buyer_id, request_id, title, created_at, updated_at) VALUES ($1, $2, $3, $4, now(), now())`, s.conversation, buyer.buyer, s.request, s.item)
	w.exec(t, `INSERT INTO procurement.request_revisions (id, request_id, revision_no, status, item, item_resolution_kind, item_resolution_label, quantity, unit, region_code, administrative_area, locality, created_at)
		VALUES ($1, $2, 1, 'ACTIVE', $3, 'BUYER_DESCRIBED', $3, 3, 'PIECE', 'TW', '63000', '63000020', now())`, s.revision, s.request, s.item)
	w.exec(t, `INSERT INTO procurement.candidate_sets (id, request_id, request_revision_id, buyer_id, created_at) VALUES ($1, $2, $3, $4, now())`, s.set, s.request, s.revision, buyer.buyer)
	w.exec(t, `INSERT INTO procurement.candidates (id, candidate_set_id, store_id, source_id, rank, created_at) VALUES ($1, $2, $3, 'p', 0, now())`, s.candidate, s.set, seller.store)
	w.exec(t, `INSERT INTO procurement.agent_runs (id, buyer_id, request_id, conversation_id, candidate_set_id, run_type, status, client_request_id, created_at, updated_at, completed_at)
		VALUES ($1, $2, $3, $4, $5, 'CANDIDATE_SEARCH', 'SUCCEEDED', $6, now(), now(), now())`, s.run, buyer.buyer, s.request, s.conversation, s.set, newUUID())
	w.exec(t, `UPDATE procurement.requests SET status = 'MATCHING' WHERE id = $1`, s.request)
	return s
}

func parsed(t *testing.T, id string) uuid.UUID {
	t.Helper()
	out, err := uuid.Parse(id)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (w *world) approved(t *testing.T, buyer actor) *stage {
	t.Helper()
	s := w.stage(t, buyer)
	preview, err := w.stack.Procurement.PreviewRfqPublication(context.Background(), procurement.PreviewRfqPublicationInput{
		BuyerID: buyer.buyer, RequestID: ids.From[ids.ProcurementRequestID](parsed(t, s.request)), ClientRequestID: uuid.NewV4(), ExpectedRevisionID: ids.From[ids.RequestRevisionID](parsed(t, s.revision)),
		LowerBoundAmount: 100, UpperBoundAmount: 900, CandidateSetID: ids.From[ids.CandidateSetID](parsed(t, s.set)), SelectedCandidateIDs: []ids.CandidateID{ids.From[ids.CandidateID](parsed(t, s.candidate))},
	})
	if err != nil {
		t.Fatal(err)
	}
	s.approval, s.approvalVersion, s.hash = preview.ApprovalID.String(), fmt.Sprint(preview.ApprovalVersion), preview.SellerFacingHash
	return s
}

func (w *world) published(t *testing.T, buyer actor) *stage {
	t.Helper()
	s := w.approved(t, buyer)
	res, err := w.procurement.ExecuteRfqPublication(context.Background(), as(buyer, executeRequest(s.stageIDs)))
	ok(t, res, err)
	s.publication = w.text(t, "SELECT id::text FROM procurement.rfq_publications WHERE request_id = $1", s.request)
	return s
}

func (w *world) quoted(t *testing.T, buyer actor) *stage {
	t.Helper()
	s := w.published(t, buyer)
	handling := int32(3)
	response, err := w.stack.Procurement.SubmitSellerResponse(context.Background(), procurement.SubmitSellerResponseInput{
		StoreID: s.seller.store, PublicationID: ids.From[ids.RfqPublicationID](parsed(t, s.publication)), ClientRequestID: uuid.NewV4(), ExpectedPublicationVersion: "1",
		ExpectedSellerFacingHash: s.hash,
		Quote: procurement.SellerQuoteInput{
			ResponseType: "MANUAL_QUOTE", OfferedQuantity: 3, Currency: "TWD", GoodsAmount: 400, ShippingAmount: 60,
			TotalAmount: 460, HandlingDays: &handling, ValidDays: 7,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	s.responseVersion = fmt.Sprint(response.Version)
	s.response = w.text(t, "SELECT id::text FROM procurement.seller_responses WHERE publication_id = $1", s.publication)
	return s
}

const itemCard = `{"stage":"ITEM","query":"蘋果","candidates":[{"categoryId":"00000000-0000-7000-8000-000000000021","label":"蘋果","path":"水果 > 蘋果"}],` +
	`"question":{"slotKey":"SLOT_KEY_ITEM_DISAMBIGUATION","prompt":"你說的是哪一個？","options":[{"optionId":"%s","label":"蘋果"}],"allowFreeText":true}}`

func (w *world) asking(t *testing.T, buyer actor) *stage {
	t.Helper()
	s := w.stage(t, buyer)
	run := newUUID()
	s.interrupt, s.option = newUUID(), "category-"+newUUID()
	w.exec(t, `INSERT INTO procurement.agent_runs (id, buyer_id, request_id, conversation_id, run_type, status, client_request_id, quota_period_start, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 'TURN', 'WAITING_FOR_INPUT', $5, now(), now(), now())`, run, buyer.buyer, s.request, s.conversation, newUUID())
	w.exec(t, `INSERT INTO procurement.agent_run_interrupts (id, run_id, request_id, interrupt_kind, status, payload, created_at)
		VALUES ($1, $2, $3, 'CLARIFICATION', 'PENDING', $4, now())`, s.interrupt, run, s.request, fmt.Sprintf(itemCard, s.option))
	s.run = run
	return s
}

func (w *world) revised(t *testing.T, buyer actor) *stage {
	t.Helper()
	s := w.stage(t, buyer)
	second := newUUID()
	w.exec(t, `UPDATE procurement.request_revisions SET status = 'SUPERSEDED', quantity = NULL, unit = NULL WHERE id = $1`, s.revision)
	w.exec(t, `INSERT INTO procurement.request_revisions (id, request_id, revision_no, parent_revision_id, status, item, item_resolution_kind, item_resolution_label, quantity, unit, region_code, administrative_area, locality, created_at)
		VALUES ($1, $2, 2, $3, 'ACTIVE', $4, 'BUYER_DESCRIBED', $4, 3, 'PIECE', 'TW', '63000', '63000020', now())`, second, s.request, s.revision, s.item)
	s.revision = second
	return s
}

func (w *world) stagedImage(t *testing.T, a actor) string {
	t.Helper()
	return w.uploads.Public(t, media.Uploader{AccountID: a.account}, "reference-"+nonce()).Token
}

func (w *world) illustrated(t *testing.T, buyer actor) *stage {
	t.Helper()
	s := w.stage(t, buyer)
	res, err := w.procurement.SubmitAnswer(context.Background(), as(buyer, answerWithImage(s.stageIDs, "", w.stagedImage(t, buyer))))
	ok(t, res, err)
	s.revision = w.text(t, "SELECT id::text FROM procurement.request_revisions WHERE request_id = $1 AND status = 'ACTIVE'", s.request)
	s.image = w.text(t, "SELECT id::text FROM procurement.request_reference_images WHERE request_id = $1", s.request)
	return s
}

func (w *world) procurementOf(buyerID ids.BuyerID) func(t *testing.T) string {
	requests := "(SELECT id FROM procurement.requests WHERE buyer_id = $1)"
	selections := []selection{
		from("procurement.requests WHERE buyer_id = $1", buyerID),
		from("procurement.conversations WHERE buyer_id = $1", buyerID),
		from("procurement.candidate_sets WHERE buyer_id = $1", buyerID),
		from("procurement.agent_runs WHERE buyer_id = $1", buyerID),
		from("procurement.turns WHERE buyer_id = $1", buyerID),
		from("procurement.rfq_publication_approvals WHERE buyer_id = $1", buyerID),
		from("procurement.rfq_publications WHERE buyer_id = $1", buyerID),
		from("procurement.buyer_quote_acceptances WHERE buyer_id = $1", buyerID),
		from("ordering.orders WHERE buyer_id = $1", buyerID),
	}
	for _, table := range []string{"request_revisions", "request_reference_images", "agent_run_interrupts", "buyer_shortlist_entries", "seller_responses"} {
		selections = append(selections, from("procurement."+table+" WHERE request_id IN "+requests, buyerID))
	}
	selections = append(selections, from("procurement.candidates WHERE candidate_set_id IN (SELECT id FROM procurement.candidate_sets WHERE buyer_id = $1)", buyerID))
	return w.snapshot(selections...)
}

type procurementField struct {
	setup func(*testing.T, actor) *stage
	own   bool
	of    func(*stageIDs) *string
	call  func(who actor, in stageIDs) (proto.Message, error)
	fresh func(string) string
}

func (w *world) probeProcurement(t *testing.T, f procurementField) probe {
	t.Helper()
	a, b := w.customer(t), w.merchant(t)
	theirs := f.setup(t, a)
	base := theirs.stageIDs
	if f.own {
		base = f.setup(t, b).stageIDs
	}
	absent := newUUID()
	if f.fresh != nil {
		absent = f.fresh(*f.of(&theirs.stageIDs))
	}
	return probe{
		target: *f.of(&theirs.stageIDs), absent: absent,
		as: func(_ *testing.T, sent string) (proto.Message, error) {
			in := base
			*f.of(&in) = sent
			return f.call(b, in)
		},
		owner: func(t *testing.T) {
			if _, err := f.call(a, theirs.stageIDs); err != nil {
				t.Fatalf("甲自己的呼叫要成功：%v", err)
			}
		},
		snapshot: w.procurementOf(a.buyer),
		secrets:  []string{theirs.item},
	}
}
