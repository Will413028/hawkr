//go:build integration

package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/paymenttest"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/fcm"
	"github.com/Will413028/hawkr/backend/internal/platform/gcis"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/resend"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type quoteWorld struct {
	t           *testing.T
	ctx         context.Context
	d           *db.DB
	ordering    *ordering.Module
	procurement *procurement.Module
	sellers     *seller.Module
	now         time.Time
	buyerID     int64
	storeID     int64
	requestID   uuid.UUID
	revisionID  uuid.UUID
	publication procurement.Publication
	unit        string
	media       *gatedMedia
	modules     quoteModules
}

type gatedMedia struct {
	*mediatest.Fake
	beforeConfirm func()
}

func (m *gatedMedia) Confirm(ctx context.Context, u media.Uploader, token string, want media.Visibility) (media.ConfirmedAsset, error) {
	if m.beforeConfirm != nil {
		m.beforeConfirm()
	}
	return m.Fake.Confirm(ctx, u, token, want)
}

type quoteTerms struct {
	goods, shipping int64
	handlingDays    int32
}

var defaultTerms = quoteTerms{goods: 400, shipping: 60, handlingDays: 3}

func newQuoteWorld(t *testing.T) *quoteWorld {
	t.Helper()
	return newQuoteWorldSelling(t, "PIECE")
}

func newQuoteWorldSelling(t *testing.T, unit string) *quoteWorld {
	t.Helper()
	return buildQuoteWorld(t, unit)
}

func buildQuoteWorld(t *testing.T, unit string, images ...string) *quoteWorld {
	t.Helper()
	ctx := context.Background()
	d, checker := pg.NewDBWithChecker(t, testdb.Jobs(), testdb.Migrations(migrations()...))
	t.Cleanup(func() {
		if errs := checker.Errors(); len(errs) != 0 {
			t.Errorf("lockorder checker 無法分析 SQL：%v", errs)
		}
		if violations := checker.Violations(); len(violations) != 0 {
			t.Errorf("鎖順序倒退：%v", violations)
		}
	})
	m := assembleQuoteModules(t, ctx, d)
	now := time.Now().UTC()
	w := &quoteWorld{t: t, ctx: ctx, d: d, ordering: m.ordering, procurement: m.procurement, sellers: m.sellers, now: now, requestID: uuid.NewV7(), revisionID: uuid.NewV7(), unit: unit, media: m.media, modules: m}

	buyerAccount := lifecycleAccount(t, ctx, m.accounts, "quote-buyer")
	profile, err := m.buyers.Profile(ctx, buyerAccount)
	w.must(err)
	w.buyerID = profile.BuyerID
	sellerAccount := lifecycleAccount(t, ctx, m.accounts, "quote-seller")
	w.storeID, err = sellerfixture.ExposableStoreNamed(ctx, d, sellerAccount, now, "報價測試店")
	w.must(err)

	w.publish(images...)
	return w
}

func (w *quoteWorld) publish(images ...string) {
	w.t.Helper()
	ctx, now := w.ctx, w.now
	set, candidate := uuid.NewV7(), uuid.NewV7()
	w.exec(`INSERT INTO procurement.requests (id, buyer_id, status, created_at, updated_at) VALUES ($1, $2, 'REQUIREMENT_READY', $3, $3)`, w.requestID, w.buyerID, now)
	w.exec(`INSERT INTO procurement.conversations (id, buyer_id, request_id, created_at, updated_at) VALUES ($1, $2, $3, $4, $4)`, uuid.NewV7(), w.buyerID, w.requestID, now)
	w.exec(`INSERT INTO procurement.request_revisions (id, request_id, revision_no, status, item, quantity, unit, region_code, administrative_area, locality, created_at)
		VALUES ($1, $2, 1, 'ACTIVE', '帆布袋', 3, $4, 'TW', '63000', '63000020', $3)`, w.revisionID, w.requestID, now, w.unit)
	if len(images) > 0 {
		w.must(w.attach(uploads(images...)...))
		w.must(w.d.Pool().QueryRow(ctx, `SELECT id FROM procurement.request_revisions WHERE request_id = $1 AND status = 'ACTIVE'`, w.requestID).Scan(&w.revisionID))
	}
	w.exec(`INSERT INTO procurement.candidate_sets (id, request_id, request_revision_id, buyer_id, created_at) VALUES ($1, $2, $3, $4, $5)`, set, w.requestID, w.revisionID, w.buyerID, now)
	w.exec(`INSERT INTO procurement.candidates (id, candidate_set_id, store_id, source_id, rank, created_at) VALUES ($1, $2, $3, 'p', 0, $4)`, candidate, set, w.storeID, now)
	w.exec(`INSERT INTO procurement.agent_runs (id, buyer_id, request_id, candidate_set_id, run_type, status, client_request_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 'CANDIDATE_SEARCH', 'SUCCEEDED', $5, $6, $6)`, uuid.NewV7(), w.buyerID, w.requestID, set, uuid.NewV7(), now)
	w.exec(`UPDATE procurement.requests SET status = 'MATCHING' WHERE id = $1`, w.requestID)

	preview, err := w.procurement.PreviewRfqPublication(ctx, procurement.PreviewRfqPublicationInput{
		BuyerID: w.buyerID, RequestID: w.requestID, ClientRequestID: uuid.NewV7(), ExpectedRevisionID: w.revisionID, LowerBoundAmount: 100, UpperBoundAmount: 900,
		CandidateSetID: set, SelectedCandidateIDs: []uuid.UUID{candidate},
	})
	w.must(err)
	w.publication, err = w.procurement.ExecuteRfqPublication(ctx, procurement.ExecuteRfqPublicationInput{
		BuyerID: w.buyerID, RequestID: w.requestID, ClientRequestID: uuid.NewV7(), ApprovalID: preview.ApprovalID, ExpectedRevisionID: w.revisionID,
		ApprovalVersion: preview.ApprovalVersion, PayloadHash: preview.SellerFacingHash,
	})
	w.must(err)
}

func (w *quoteWorld) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *quoteWorld) exec(sql string, args ...any) {
	w.t.Helper()
	_, err := w.d.Pool().Exec(w.ctx, sql, args...)
	w.must(err)
}

func (w *quoteWorld) count(sql string, args ...any) int {
	w.t.Helper()
	var n int
	w.must(w.d.Pool().QueryRow(w.ctx, "SELECT count(*) FROM "+sql, args...).Scan(&n))
	return n
}

func (w *quoteWorld) quote(terms quoteTerms) procurement.AcceptSellerQuoteInput {
	w.t.Helper()
	response, err := w.procurement.SubmitSellerResponse(w.ctx, procurement.SubmitSellerResponseInput{
		StoreID: w.storeID, PublicationID: w.publication.ID, ClientRequestID: uuid.NewV7(), ExpectedPublicationVersion: "1",
		ExpectedSellerFacingHash: w.publication.SellerFacingHash,
		Quote: procurement.SellerQuoteInput{
			ResponseType: "MANUAL_QUOTE", OfferedQuantity: 3,
			Currency: "TWD", GoodsAmount: terms.goods, ShippingAmount: terms.shipping,
			TotalAmount: terms.goods + terms.shipping, HandlingDays: &terms.handlingDays, ValidDays: 7,
		},
	})
	w.must(err)
	var responseID uuid.UUID
	w.must(w.d.Pool().QueryRow(w.ctx, `SELECT id FROM procurement.seller_responses WHERE publication_id = $1 AND store_id = $2`, w.publication.ID, w.storeID).Scan(&responseID))
	return procurement.AcceptSellerQuoteInput{
		BuyerID: w.buyerID, RequestID: w.requestID, ClientRequestID: uuid.NewV7(), ResponseID: responseID,
		ExpectedVersion: response.Version, ExpectedSellerFacingHash: w.publication.SellerFacingHash,
		Recipient: ordering.ShippingRecipient{ReceiverName: "收件人甲", ReceiverPhone: "0912345678", Destination: postaladdr.Address{
			RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000020", Lines: []string{"測試路一段99號", "5 樓"},
		}},
	}
}

func (w *quoteWorld) accept(in procurement.AcceptSellerQuoteInput) procurement.QuoteAcceptance {
	w.t.Helper()
	a, err := w.procurement.AcceptSellerQuote(w.ctx, in)
	w.must(err)
	return a
}

func (w *quoteWorld) wantNothingCreated() {
	w.t.Helper()
	if a, o := w.count("procurement.buyer_quote_acceptances"), w.count("ordering.orders"); a != 0 || o != 0 {
		w.t.Fatalf("被拒的接受留下了接受單 %d 筆、訂單 %d 筆", a, o)
	}
}

func (w *quoteWorld) orderStatus(orderNo string) string {
	w.t.Helper()
	var status string
	w.must(w.d.Pool().QueryRow(w.ctx, `SELECT status FROM ordering.orders WHERE order_no = $1`, orderNo).Scan(&status))
	return status
}

func (w *quoteWorld) acceptanceState(id uuid.UUID) string {
	w.t.Helper()
	var state string
	w.must(w.d.Pool().QueryRow(w.ctx, `SELECT state FROM procurement.buyer_quote_acceptances WHERE id = $1`, id).Scan(&state))
	return state
}

func wantReason(t *testing.T, err error, reason apperr.Reason) {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindFailedPrecondition || ae.Reason != reason {
		t.Fatalf("要 FAILED_PRECONDITION %v，得到 %v", reason, err)
	}
}

func TestEveryUnitGoesFromInquiryToOrder(t *testing.T) {
	for _, unit := range []string{"PIECE", "SET", "BOX", "PACK", "PAIR", "KILOGRAM", "METER"} {
		t.Run(unit, func(t *testing.T) {
			w := newQuoteWorldSelling(t, unit)
			a := w.accept(w.quote(defaultTerms))
			var got string
			var quantity int32
			w.must(w.d.Pool().QueryRow(w.ctx, `SELECT i.unit, i.quantity FROM ordering.orders o JOIN ordering.order_items i ON i.order_id = o.id WHERE o.order_no = $1`, a.OrderNo).Scan(&got, &quantity))
			if got != unit || quantity != 3 {
				t.Fatalf("訂單品項單位與數量 = %s %d，要 %s 3", got, quantity, unit)
			}
		})
	}
}

func TestAcceptSellerQuoteCreatesTheOrderWithTheQuotedFieldsAndReplaysIt(t *testing.T) {
	w := newQuoteWorld(t)
	in := w.quote(defaultTerms)

	seen, err := w.procurement.ListSellerResponses(w.ctx, procurement.ListSellerResponsesInput{BuyerID: w.buyerID, RequestID: w.requestID, PublicationID: w.publication.ID})
	w.must(err)
	if len(seen.Responses) != 1 || seen.Responses[0].ID != in.ResponseID || seen.Responses[0].Quote.GoodsAmount != 400 || seen.Responses[0].Quote.ShippingAmount != 60 || seen.Responses[0].Quote.TotalAmount != 460 {
		t.Fatalf("買家看到的報價 = %+v", seen.Responses)
	}
	checkout, err := w.procurement.PreviewQuoteCheckout(w.ctx, procurement.PreviewQuoteCheckoutInput{BuyerID: w.buyerID, RequestID: w.requestID, ResponseID: in.ResponseID, ExpectedVersion: in.ExpectedVersion})
	w.must(err)
	if checkout.GoodsAmount != 400 || checkout.ShippingAmount != 60 || checkout.TotalAmount != 460 {
		t.Fatalf("結帳預覽金額 = %d %d %d", checkout.GoodsAmount, checkout.ShippingAmount, checkout.TotalAmount)
	}
	a := w.accept(in)

	var source, status, name, phone, postal, line1, line2, area, locality, title, sku, quantity, unit string
	var subtotal, shipping, payable, lineTotal int64
	var handling int32
	var acceptanceID uuid.UUID
	var skuNil, productNil, priceNil bool
	var due time.Time
	w.must(w.d.Pool().QueryRow(w.ctx, `SELECT o.source_kind, o.status, o.receiver_name, o.receiver_phone, o.postal_code, o.address_line1, o.address_line2, o.administrative_area, o.locality,
		o.items_subtotal, o.shipping_fee, o.payable_amount, o.handling_days, o.quote_acceptance_id, o.payment_due_at,
		i.product_title, i.sku_name, i.quantity::float8::text, i.unit, i.line_total, i.sku_id IS NULL, i.product_id IS NULL, i.unit_price IS NULL
		FROM ordering.orders o JOIN ordering.order_items i ON i.order_id = o.id WHERE o.order_no = $1`, a.OrderNo).Scan(
		&source, &status, &name, &phone, &postal, &line1, &line2, &area, &locality, &subtotal, &shipping, &payable, &handling, &acceptanceID, &due,
		&title, &sku, &quantity, &unit, &lineTotal, &skuNil, &productNil, &priceNil))
	if source != "QUOTE" || status != "PENDING_PAYMENT" || name != "收件人甲" || phone != "0912345678" || postal != "110" || line1 != "測試路一段99號" || line2 != "5 樓" || area != "63000" || locality != "63000020" {
		t.Fatalf("訂單收件資料 = %s %s %s %s %s %s %s %s %s", source, status, name, phone, postal, line1, line2, area, locality)
	}
	if subtotal != 400 || shipping != 60 || payable != 460 || handling != 3 || acceptanceID != a.ID {
		t.Fatalf("訂單金額與來源 = %d %d %d %d %s", subtotal, shipping, payable, handling, acceptanceID)
	}
	if title != "帆布袋" || sku != "" || quantity != "3" || unit != "PIECE" || lineTotal != 400 || !skuNil || !productNil || !priceNil {
		t.Fatalf("明細 = %q %q %s %s %d %v %v %v", title, sku, quantity, unit, lineTotal, skuNil, productNil, priceNil)
	}
	if a.PaymentDeadline == nil || !a.PaymentDeadline.Equal(due) {
		t.Fatalf("付款期限 %v 要等於訂單的 %v", a.PaymentDeadline, due)
	}

	again := w.accept(in)
	if !again.Replayed || again.ID != a.ID || again.OrderNo != a.OrderNo {
		t.Fatalf("重送 = %+v", again)
	}
	if n := w.count("ordering.orders"); n != 1 {
		t.Fatalf("重送後訂單 %d 筆", n)
	}
}

func TestAcceptSellerQuoteRefusesAnotherAreaAndAChangedAddressOnReplay(t *testing.T) {
	w := newQuoteWorld(t)
	in := w.quote(defaultTerms)
	elsewhere := in
	elsewhere.Recipient.Destination.Locality = "63000030"
	_, err := w.procurement.AcceptSellerQuote(w.ctx, elsewhere)
	wantReason(t, err, apperr.ReasonRfqDestinationMismatch)
	w.wantNothingCreated()

	a := w.accept(in)
	moved := in
	moved.Recipient.Destination.Lines = []string{"測試路一段100號"}
	_, err = w.procurement.AcceptSellerQuote(w.ctx, moved)
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("同一個 client_request_id 換地址要回冪等衝突：%v", err)
	}
	if n := w.count("ordering.orders"); n != 1 || w.acceptanceState(a.ID) != "ACTIVE" {
		t.Fatalf("衝突不得再建單：訂單 %d 筆", n)
	}
}

func TestDeletingTheConversationClosesTheQuoteRequest(t *testing.T) {
	w := newQuoteWorld(t)
	in := w.quote(defaultTerms)
	var conversationID uuid.UUID
	w.must(w.d.Pool().QueryRow(w.ctx, `SELECT id FROM procurement.conversations WHERE request_id = $1`, w.requestID).Scan(&conversationID))
	w.must(w.procurement.DeleteConversation(w.ctx, w.buyerID, conversationID))

	days := int32(3)
	_, err := w.procurement.SubmitSellerResponse(w.ctx, procurement.SubmitSellerResponseInput{
		StoreID: w.storeID, PublicationID: w.publication.ID, ClientRequestID: uuid.NewV7(), ExpectedPublicationVersion: "1",
		ExpectedSellerFacingHash: w.publication.SellerFacingHash, ExpectedResponseVersion: "1",
		Quote: procurement.SellerQuoteInput{ResponseType: "MANUAL_QUOTE", OfferedQuantity: 3, Currency: "TWD", GoodsAmount: 400, ShippingAmount: 60, TotalAmount: 460, HandlingDays: &days, ValidDays: 7},
	})
	wantReason(t, err, apperr.ReasonRfqRequestClosed)
	detail, err := w.procurement.GetSellerPublication(w.ctx, w.storeID, w.publication.ID)
	w.must(err)
	page, err := w.procurement.ListSellerPublications(w.ctx, w.storeID, 0, "")
	w.must(err)
	if detail.WriteClosedReason != "REQUEST_CLOSED" || len(page.Items) != 1 || page.Items[0].WriteClosedReason != "REQUEST_CLOSED" {
		t.Fatalf("讀取要同一個原因：%q %+v", detail.WriteClosedReason, page.Items)
	}
	_, err = w.procurement.AcceptSellerQuote(w.ctx, in)
	if apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("對話刪除後接受 = %v，要 NOT_FOUND", err)
	}
	w.wantNothingCreated()
}

func TestAcceptSellerQuoteLeavesNothingWhenTheCalendarDoesNotCoverTheOrder(t *testing.T) {
	w := newQuoteWorld(t)
	in := w.quote(defaultTerms)
	w.exec(`DELETE FROM bizcalendar.days`)
	_, err := w.procurement.AcceptSellerQuote(w.ctx, in)
	wantReason(t, err, apperr.ReasonCheckoutCalendarNotCovered)
	w.wantNothingCreated()
}

func TestAcceptSellerQuoteRejectsAnInactiveBuyer(t *testing.T) {
	w := newQuoteWorld(t)
	in := w.quote(defaultTerms)
	w.exec(`UPDATE buyer.buyers SET status = 'PENDING_DELETION' WHERE buyer_id = $1`, w.buyerID)
	_, err := w.procurement.AcceptSellerQuote(w.ctx, in)
	wantReason(t, err, apperr.ReasonRfqBuyerInactive)
	w.wantNothingCreated()
}

func (w *quoteWorld) suspension() seller.CreateMeasureInput {
	reviewBy := time.Now().Add(24 * time.Hour)
	return seller.CreateMeasureInput{
		AdminID: 1, StoreID: w.storeID, Kind: seller.MeasureSuspension, StatementToSeller: "風險措施", Note: "測試",
		ReviewBy: &reviewBy, Risk: &seller.RiskBasis{Ground: seller.RiskFraud},
	}
}

func TestAcceptSellerQuoteRejectsASuspendedStore(t *testing.T) {
	w := newQuoteWorld(t)
	in := w.quote(defaultTerms)
	_, err := w.sellers.CreateMeasure(w.ctx, w.suspension())
	w.must(err)
	_, err = w.procurement.AcceptSellerQuote(w.ctx, in)
	wantReason(t, err, apperr.ReasonRfqStoreNotOpen)
	w.wantNothingCreated()
}

func TestStoreSuspensionCancellationReleasesTheQuoteAcceptance(t *testing.T) {
	w := newQuoteWorld(t)
	a := w.accept(w.quote(defaultTerms))
	_, err := w.sellers.CreateMeasure(w.ctx, w.suspension())
	w.must(err)
	w.must(w.ordering.CancelStorePendingOrders(w.ctx, w.storeID, uuid.NewV7()))
	if status, state := w.orderStatus(a.OrderNo), w.acceptanceState(a.ID); status != "CANCELLED" || state != "CANCELLED" {
		t.Fatalf("status=%s state=%s", status, state)
	}
}

func (w *quoteWorld) wantAcceptWaitsFor(in procurement.AcceptSellerQuoteInput, hold func(tx context.Context) error) {
	w.t.Helper()
	result := make(chan error, 1)
	finished := false
	var early error
	w.must(w.d.InTx(w.ctx, func(tx context.Context) error {
		if err := hold(tx); err != nil {
			return err
		}
		go func() {
			_, err := w.procurement.AcceptSellerQuote(w.ctx, in)
			result <- err
		}()
		limit := time.After(10 * time.Second)
		for {
			select {
			case early = <-result:
				finished = true
				return nil
			case <-limit:
				return errors.New("接受報價沒有進入鎖等待也沒有結束")
			case <-time.After(20 * time.Millisecond):
			}
			var waiting int
			if err := w.d.Pool().QueryRow(w.ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting); err != nil {
				return err
			}
			if waiting > 0 {
				return nil
			}
		}
	}))
	if finished {
		w.t.Fatalf("擋接受的 transaction 尚未 commit，接受就結束了：%v", early)
	}
	wantReason(w.t, <-result, apperr.ReasonRfqStoreNotOpen)
	w.wantNothingCreated()
}

func TestAcceptSellerQuoteWaitsForAConcurrentSuspensionAndThenRejects(t *testing.T) {
	w := newQuoteWorld(t)
	w.wantAcceptWaitsFor(w.quote(defaultTerms), func(tx context.Context) error {
		_, err := w.sellers.CreateMeasure(tx, w.suspension())
		return err
	})
}

func TestAcceptSellerQuoteWaitsForAConcurrentStoreChangeAndThenRejects(t *testing.T) {
	w := newQuoteWorld(t)
	w.wantAcceptWaitsFor(w.quote(defaultTerms), func(tx context.Context) error {
		if _, err := w.d.Conn(tx).Exec(tx, `SELECT 1 FROM seller.stores WHERE store_id = $1 FOR NO KEY UPDATE`, w.storeID); err != nil {
			return err
		}
		_, err := w.d.Conn(tx).Exec(tx, `UPDATE seller.stores SET logo_key = NULL, logo_asset_id = NULL WHERE store_id = $1`, w.storeID)
		return err
	})
}

func TestAcceptSellerQuoteLeavesNoOrderWhenTheAcceptanceIsNotWritten(t *testing.T) {
	w := newQuoteWorld(t)
	in := w.quote(defaultTerms)
	w.exec(`CREATE FUNCTION public.skip_acceptance() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NULL; END $$`)
	w.exec(`CREATE TRIGGER skip_acceptance BEFORE INSERT ON procurement.buyer_quote_acceptances FOR EACH ROW EXECUTE FUNCTION public.skip_acceptance()`)
	if _, err := w.procurement.AcceptSellerQuote(w.ctx, in); err == nil {
		t.Error("接受單沒寫進去要回錯誤")
	}
	w.wantNothingCreated()
}

func TestConcurrentAcceptancesCreateExactlyOneOrder(t *testing.T) {
	w := newQuoteWorld(t)
	first := w.quote(defaultTerms)
	errs := make(chan error, 2)
	start := make(chan struct{})
	for range 2 {
		in := first
		in.ClientRequestID = uuid.NewV7()
		go func() {
			<-start
			_, err := w.procurement.AcceptSellerQuote(w.ctx, in)
			errs <- err
		}()
	}
	close(start)
	var failures []error
	for range 2 {
		if err := <-errs; err != nil {
			failures = append(failures, err)
		}
	}
	if len(failures) != 1 {
		t.Fatalf("要恰好一個失敗：%v", failures)
	}
	wantReason(t, failures[0], apperr.ReasonRfqCheckoutAlreadyActive)
	if a, o := w.count("procurement.buyer_quote_acceptances"), w.count("ordering.orders"); a != 1 || o != 1 {
		t.Fatalf("接受單 %d 筆、訂單 %d 筆", a, o)
	}
}

func TestPaymentTimeoutReleasesTheQuoteForANewAcceptance(t *testing.T) {
	w := newQuoteWorld(t)
	in := w.quote(defaultTerms)
	a := w.accept(in)
	w.exec(`UPDATE ordering.orders SET payment_due_at = now() - interval '1 hour' WHERE order_no = $1`, a.OrderNo)
	w.must(w.ordering.CancelExpiredPayments(w.ctx))
	if status, state := w.orderStatus(a.OrderNo), w.acceptanceState(a.ID); status != "CANCELLED" || state != "CANCELLED" {
		t.Fatalf("status=%s state=%s", status, state)
	}
	replay := w.accept(in)
	if !replay.Replayed || replay.OrderNo != a.OrderNo {
		t.Fatalf("同一個請求回原訂單：%+v", replay)
	}
	again := in
	again.ClientRequestID = uuid.NewV7()
	b := w.accept(again)
	if b.OrderNo == a.OrderNo || w.orderStatus(b.OrderNo) != "PENDING_PAYMENT" {
		t.Fatalf("同一份報價要能再接受：%+v", b)
	}
}

func (w *quoteWorld) pay(a procurement.QuoteAcceptance) {
	w.t.Helper()
	w.must(w.d.InTx(w.ctx, func(tx context.Context) error {
		return w.ordering.OnPaymentChanged(tx, paymentSucceeded(a.OrderNo, a.AcceptedDealPrice))
	}))
}

func TestPaidQuoteOrderUsesTheQuotedHandlingDaysAndCanShipAndBeCancelledWhenOverdue(t *testing.T) {
	w := newQuoteWorld(t)
	in := w.quote(defaultTerms)
	a := w.accept(in)
	w.pay(a)
	var paid, due time.Time
	w.must(w.d.Pool().QueryRow(w.ctx, `SELECT paid_at, handling_due_at FROM ordering.orders WHERE order_no = $1`, a.OrderNo).Scan(&paid, &due))
	var businessDays int
	w.must(w.d.Pool().QueryRow(w.ctx, `SELECT count(*) FROM bizcalendar.days WHERE NOT holiday AND day > ($1::timestamptz AT TIME ZONE 'Asia/Taipei')::date AND day < ($2::timestamptz AT TIME ZONE 'Asia/Taipei')::date`, paid, due).Scan(&businessDays))
	if businessDays != 3 {
		t.Fatalf("出貨期限距付款 %d 個營業日，要 3（%s → %s）", businessDays, paid, due)
	}

	w.exec(`UPDATE ordering.orders SET handling_due_at = now() - interval '1 hour' WHERE order_no = $1`, a.OrderNo)
	w.must(w.ordering.CancelOverdueUnshipped(w.ctx))
	if status, state := w.orderStatus(a.OrderNo), w.acceptanceState(a.ID); status != "CANCELLED" || state != "CANCELLED" {
		t.Fatalf("status=%s state=%s", status, state)
	}

	again := in
	again.ClientRequestID = uuid.NewV7()
	b := w.accept(again)
	w.pay(b)
	shipped, err := w.ordering.ShipOrder(w.ctx, ordering.ShipOrderInput{StoreID: w.storeID, OrderNo: b.OrderNo, Carrier: ordering.CarrierBlackCat, TrackingNo: "TRK-QUOTE"})
	w.must(err)
	if shipped.Status != ordering.StatusShipped {
		t.Fatalf("出貨 = %+v", shipped)
	}
}

func TestZeroPayableQuoteOrderIsPaidImmediately(t *testing.T) {
	w := newQuoteWorld(t)
	a := w.accept(w.quote(quoteTerms{handlingDays: 2}))
	if a.PaymentDeadline != nil || w.orderStatus(a.OrderNo) != "PAID" {
		t.Fatalf("0 元單 = %+v %s", a, w.orderStatus(a.OrderNo))
	}
	if n := w.count("ordering.orders WHERE order_no = $1 AND paid_at IS NOT NULL AND handling_due_at IS NOT NULL", a.OrderNo); n != 1 {
		t.Fatal("0 元單要有付款時間與出貨期限")
	}
}

type quoteModules struct {
	accounts    *identity.Module
	buyers      *buyer.Module
	sellers     *seller.Module
	ordering    *ordering.Module
	procurement *procurement.Module
	media       *gatedMedia
	bus         *events.Bus
}

func assembleQuoteModules(t *testing.T, ctx context.Context, d *db.DB) quoteModules {
	t.Helper()
	bus := events.NewBus()
	queue, err := jobs.NewInsertOnly(d)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	clock := time.Now
	accounts := identity.New(identity.Deps{DB: d, Events: bus, Now: clock, Logger: logger})
	buyers := buyer.New(buyer.Deps{DB: d, Events: bus, Now: clock, Logger: logger})
	subscribeBuyerLifecycle(bus, buyers)
	med := mediatest.NewFake()
	attachments := &gatedMedia{Fake: mediatest.NewFake()}
	contentMatch := contentmatch.New(d, clock, uuid.NewV7)
	audit := adminaudit.New(d, clock)
	calendar := bizcalendar.New(d, audit)
	if _, err := d.Conn(ctx).Exec(ctx, `INSERT INTO bizcalendar.days (day, holiday, note)
SELECT d::date, EXTRACT(ISODOW FROM d)::int IN (6, 7), ''
FROM generate_series(date_trunc('year', $1::date)::date, (date_trunc('year', $1::date) + interval '2 years - 1 day')::date, '1 day'::interval) AS d
ON CONFLICT (day) DO NOTHING`, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	box := newInbox(d, queue, logger)
	payments := sellerfixture.PaymentWithQueue(payment.Deps{DB: d, Events: bus, Inbox: box, Audit: adminaudit.New(d, time.Now), Provider: paymenttest.Provider(paymenttest.NewFake()), Identity: accounts, Now: time.Now, Logger: logger}, queue)
	registry, err := gcis.New(gcis.Config{BaseURL: "https://example.test"})
	if err != nil {
		t.Fatal(err)
	}
	sellers := sellerfixture.SellerWithFakes(seller.Deps{DB: d, Events: bus, Identity: accounts, ProductStores: sellerProducts{catalog: catalog.NewReader(d, clock)}, KYCMAC: sealtest.MAC(t), Payment: payments, Now: clock, Logger: logger, Calendar: calendar, ContentMatch: contentMatch, Audit: audit}, sellerfixture.SellerFakes{Jobs: queue, Media: med, Registry: registry})
	catalogModule := newCatalogWithFakes(d, bus, med, buyers, sellers, queue, contentMatch, clock)
	couponModule := newCoupon(d, queue, sellers, buyers, bus)
	cartModule := newCart(d, queue, catalogModule, sellers, buyers)
	orderingModule := orderingWithFakes(ordering.Ports{Parties: accountParties(d), DB: d, Events: bus, Jobs: queue, Calendar: calendar, Buyers: buyers, Stores: sellers, Catalog: catalogModule, Cart: cartModule, Coupon: couponModule, Payments: payments, Media: med, Logger: logger})
	notificationModule := newNotification(d, accounts, buyers, sellers, couponModule, moderation.NewCaseReader(d), queue, box, notificationProviders{
		push: fcm.NewFakeSender(fcm.NewFake(logger)), mail: resend.NewFakeSender(resend.NewFake(logger)), suppression: notification.SuppressionKeys{Current: []byte(devSuppressionKey)},
	}, rpc.Images{}, logger)
	events.SubscribeNamed(bus, ordering.SellerOrdersChangedSubscriber, notificationModule.OnSellerOrdersChanged)
	ports := procurement.PortsOf(procurementServeDeps(d, queue, buyers, sellers, orderingModule, nil, bus, logger))
	ports.Media = attachments
	procurementModule := procurement.NewWithPorts(ports)
	events.Subscribe(bus, orderingModule.OnStoreSuspended)
	subscribeProcurement(bus, procurementSubscriberWithMedia(d, bus, queue, mediatest.NewFake(), logger))
	return quoteModules{accounts: accounts, buyers: buyers, sellers: sellers, ordering: orderingModule, procurement: procurementModule, media: attachments, bus: bus}
}

func paymentSucceeded(orderNo string, amount int64) payment.PaymentChanged {
	return payment.PaymentChanged{
		PaymentID: uuid.NewV7(), Status: payment.PaymentSucceeded, PaidAt: new(time.Now().UTC()),
		Orders: []payment.PaymentOrderReceivable{{OrderNo: orderNo, Amount: amount, Currency: "TWD"}},
	}
}

func procurementSubscriberWithMedia(d *db.DB, bus *events.Bus, queue *jobs.Client, med *mediatest.Fake, logger *slog.Logger) *procurement.Module {
	ports := procurement.SubscriberPortsOf(procurement.SubscriberDeps{DB: d, Now: time.Now, Logger: logger, Events: bus, Jobs: queue})
	ports.Media = med
	return procurement.NewWithPorts(ports)
}

func accountParties(d *db.DB) preservation.PartyAccounts {
	return preservation.PartyAccounts{Buyers: buyer.AccountLookup(d), Stores: seller.AccountLookup(d)}
}
