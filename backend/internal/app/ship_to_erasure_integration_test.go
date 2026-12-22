//go:build integration

package app

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
)

const day = 24 * time.Hour

func (w *quoteWorld) eraseAt(at time.Time, out io.Writer) error {
	w.t.Helper()
	m := procurement.New(procurement.Deps{DB: w.d, Now: func() time.Time { return at }, Logger: slog.New(slog.NewTextHandler(out, nil)), Events: events.NewBus()})
	ctx, cancel := context.WithTimeout(w.ctx, 30*time.Second)
	defer cancel()
	return m.EraseDueShipTos(ctx)
}

func (w *quoteWorld) erase(at time.Time) {
	w.t.Helper()
	w.must(w.eraseAt(at, io.Discard))
}

func (w *quoteWorld) erased(shipTo uuid.UUID) bool {
	w.t.Helper()
	return w.count("procurement.request_ship_tos WHERE id = $1 AND erased_at IS NOT NULL AND receiver_name IS NULL AND receiver_phone IS NULL AND postal_code IS NULL AND address_line1 IS NULL AND address_line2 IS NULL", shipTo) == 1
}

func (w *quoteWorld) publishedShipTo() uuid.UUID {
	w.t.Helper()
	var id uuid.UUID
	w.must(w.d.Pool().QueryRow(w.ctx, `SELECT ship_to_id FROM procurement.request_revisions WHERE id = $1`, w.revisionID).Scan(&id))
	return id
}

func (w *quoteWorld) wantErased(shipTo uuid.UUID, want bool) {
	w.t.Helper()
	if got := w.erased(shipTo); got != want {
		w.t.Fatalf("收件明細已清除 = %v，要 %v", got, want)
	}
}

func (w *quoteWorld) shipToRow(request uuid.UUID) uuid.UUID {
	w.t.Helper()
	id := uuid.NewV7()
	w.exec(`INSERT INTO procurement.request_ship_tos (id, request_id, receiver_name, receiver_phone, postal_code, address_line1, created_at)
		VALUES ($1, $2, '收件人甲', '0912345678', '110', '秘密路一段99號', $3)`, id, request, w.now)
	return id
}

func (w *quoteWorld) unpublished(conversationUpdated time.Time) (uuid.UUID, uuid.UUID) {
	w.t.Helper()
	request := uuid.NewV7()
	w.exec(`INSERT INTO procurement.requests (id, buyer_id, status, created_at, updated_at) VALUES ($1, $2, 'CLARIFYING', $3, $3)`, request, w.buyerID, w.now)
	w.exec(`INSERT INTO procurement.conversations (id, buyer_id, request_id, created_at, updated_at) VALUES ($1, $2, $3, $4, $4)`, uuid.NewV7(), w.buyerID, request, conversationUpdated)
	return request, w.shipToRow(request)
}

func (w *quoteWorld) conversationID() uuid.UUID {
	w.t.Helper()
	var id uuid.UUID
	w.must(w.d.Pool().QueryRow(w.ctx, `SELECT id FROM procurement.conversations WHERE request_id = $1`, w.requestID).Scan(&id))
	return id
}

func TestErasureKeepsTheAddressUntilTheResponseDeadlineHasPassedInTaipei(t *testing.T) {
	w := newQuoteWorld(t)
	shipTo := w.publishedShipTo()
	y, m, d := twtime.Day(w.now).AddDate(0, 0, 30).Date()
	w.erase(time.Date(y, m, d, 23, 59, 59, 0, twtime.Taipei))
	w.wantErased(shipTo, false)
	w.erase(time.Date(y, m, d+1, 0, 0, 0, 0, twtime.Taipei))
	w.wantErased(shipTo, true)
}

func TestErasureKeepsTheAddressWhileAQuoteIsStillValid(t *testing.T) {
	w := newQuoteWorld(t)
	shipTo := w.publishedShipTo()
	until := w.now.Add(40 * day).Truncate(time.Microsecond)
	w.quoteUntil(defaultTerms, until)
	w.erase(until)
	w.wantErased(shipTo, false)
	w.erase(until.Add(time.Microsecond))
	w.wantErased(shipTo, true)
}

func TestErasureIgnoresQuotesThatNoLongerStand(t *testing.T) {
	for name, lapse := range map[string]func(*quoteWorld){
		"撤回": func(w *quoteWorld) {
			in := w.quoteUntil(defaultTerms, w.now.Add(80*day))
			_, err := w.procurement.WithdrawSellerResponse(w.ctx, w.storeID, w.publication.ID, in.ResponseID, "1", "")
			w.must(err)
		},
		"婉拒": func(w *quoteWorld) {
			w.quoteUntil(defaultTerms, w.now.Add(80*day))
			_, err := w.procurement.DeclineRfqPublication(w.ctx, w.storeID, w.publication.ID, "")
			w.must(err)
		},
		"過期": func(w *quoteWorld) { w.quote(defaultTerms) },
		"被新版取代": func(w *quoteWorld) {
			in := w.quoteUntil(defaultTerms, w.now.Add(80*day))
			w.exec(`INSERT INTO procurement.seller_response_versions (id, seller_response_id, version, response_type, spec_note, unit_basis_quantity, unit_basis_unit,
					offered_quantity, offered_quantity_unit, conversion_basis, currency, goods_amount, shipping_amount, tax_amount, tax_inclusion_basis, total_amount, handling_days,
					promised_delivery_at, valid_until, terms_note, deviation_disclosure, publication_version, client_request_id, submitted_at, created_at)
				SELECT $2, seller_response_id, 2, response_type, spec_note, unit_basis_quantity, unit_basis_unit,
					offered_quantity, offered_quantity_unit, conversion_basis, currency, goods_amount, shipping_amount, tax_amount, tax_inclusion_basis, total_amount, handling_days,
					promised_delivery_at, $3, terms_note, deviation_disclosure, publication_version, $4, submitted_at, created_at
				FROM procurement.seller_response_versions WHERE seller_response_id = $1`, in.ResponseID, uuid.NewV7(), w.now.Add(time.Hour), uuid.NewV7())
			w.exec(`UPDATE procurement.seller_responses SET latest_version = 2 WHERE id = $1`, in.ResponseID)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newQuoteWorld(t)
			shipTo := w.publishedShipTo()
			lapse(w)
			w.erase(w.now.Add(40 * day))
			w.wantErased(shipTo, true)
		})
	}
}

func TestErasureKeepsTheAddressUntilTheOrderShips(t *testing.T) {
	w := newQuoteWorld(t)
	shipTo := w.publishedShipTo()
	a := w.accept(w.quote(defaultTerms))
	w.pay(a)
	w.erase(w.now.Add(40 * day))
	w.wantErased(shipTo, false)

	_, err := w.ordering.ShipOrder(w.ctx, ordering.ShipOrderInput{StoreID: w.storeID, OrderNo: a.OrderNo, Carrier: ordering.CarrierBlackCat, TrackingNo: "TRK-ERASE"})
	w.must(err)
	var first time.Time
	w.must(w.d.Pool().QueryRow(w.ctx, `SELECT shipped_at FROM procurement.buyer_quote_acceptances WHERE id = $1`, a.ID).Scan(&first))
	w.must(w.d.InTx(w.ctx, func(tx context.Context) error {
		return w.procurement.OnOrderShipped(tx, ordering.OrderShipped{OrderNo: a.OrderNo, ShippedAt: first.Add(time.Hour)})
	}))
	var again time.Time
	w.must(w.d.Pool().QueryRow(w.ctx, `SELECT shipped_at FROM procurement.buyer_quote_acceptances WHERE id = $1`, a.ID).Scan(&again))
	if !again.Equal(first) || w.acceptanceState(a.ID) != "ACTIVE" {
		t.Fatalf("重送不改第一次的出貨時間、成交維持 ACTIVE：%s → %s %s", first, again, w.acceptanceState(a.ID))
	}
	w.erase(w.now.Add(40 * day))
	w.wantErased(shipTo, true)
}

func TestAnErasureRunBetweenAcceptanceAndPaymentTimeoutLeavesTheQuoteAcceptable(t *testing.T) {
	w := newQuoteWorld(t)
	shipTo := w.publishedShipTo()
	in := w.quote(defaultTerms)
	a := w.accept(in)
	w.erase(w.now.Add(40 * day))
	w.wantErased(shipTo, false)
	w.exec(`UPDATE ordering.orders SET payment_due_at = now() - interval '1 hour' WHERE order_no = $1`, a.OrderNo)
	w.must(w.ordering.CancelExpiredPayments(w.ctx))
	again := in
	again.ClientRequestID = uuid.NewV7()
	if b := w.accept(again); b.OrderNo == a.OrderNo {
		t.Fatalf("要建新訂單：%+v", b)
	}
}

func TestErasureOfAnUnpublishedRequestWaitsThirtyIdleDays(t *testing.T) {
	w := newQuoteWorld(t)
	at := w.now.Add(day).Truncate(time.Microsecond)
	_, idle := w.unpublished(at.Add(-30 * day))
	_, active := w.unpublished(at.Add(-30*day + time.Microsecond))
	w.erase(at)
	w.wantErased(idle, true)
	w.wantErased(active, false)
}

func TestErasureDecidesAReplacedAddressByIdlenessAndThePublishedOneByItsPublication(t *testing.T) {
	for name, c := range map[string]struct {
		at, updated            time.Duration
		publishedGone, newGone bool
	}{
		"舊地址的發布未結束、新地址閒置":  {day, -40 * day, false, true},
		"舊地址的發布已結束、新地址未閒置": {40 * day, 39 * day, true, false},
	} {
		t.Run(name, func(t *testing.T) {
			w := newQuoteWorld(t)
			published := w.publishedShipTo()
			replaced := w.shipToRow(w.requestID)
			w.exec(`UPDATE procurement.conversations SET updated_at = $2 WHERE request_id = $1`, w.requestID, w.now.Add(c.updated))
			w.erase(w.now.Add(c.at))
			w.wantErased(published, c.publishedGone)
			w.wantErased(replaced, c.newGone)
		})
	}
}

func TestErasureSkipsALockedRowAndStillClearsTheOthers(t *testing.T) {
	w := newQuoteWorld(t)
	at := w.now.Add(40 * day)
	published := w.publishedShipTo()
	lockedRequest, lockedByRequest := w.unpublished(w.now)
	_, lockedByRow := w.unpublished(w.now)
	_, free := w.unpublished(w.now)
	for name, lock := range map[string]struct {
		sql string
		id  uuid.UUID
	}{
		"需求列": {`SELECT 1 FROM procurement.requests WHERE id = $1 FOR UPDATE`, lockedRequest},
		"發布列": {`SELECT 1 FROM procurement.rfq_publications WHERE id = $1 FOR SHARE`, w.publication.ID},
		"明細列": {`SELECT 1 FROM procurement.request_ship_tos WHERE id = $1 FOR UPDATE`, lockedByRow},
	} {
		tx, err := w.d.Pool().Begin(w.ctx)
		w.must(err)
		t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
		if _, err := tx.Exec(w.ctx, lock.sql, lock.id); err != nil {
			t.Fatalf("%s：%v", name, err)
		}
	}
	w.erase(at)
	w.wantErased(free, true)
	w.wantErased(published, false)
	w.wantErased(lockedByRequest, false)
	w.wantErased(lockedByRow, false)
}

func TestErasureContinuesPastAFailingRowAndLogsNoAddress(t *testing.T) {
	w := newQuoteWorld(t)
	broken, brokenShipTo := w.unpublished(w.now)
	w.exec(`DELETE FROM procurement.conversations WHERE request_id = $1`, broken)
	_, free := w.unpublished(w.now)
	var log bytes.Buffer
	err := w.eraseAt(w.now.Add(40*day), &log)
	if err == nil {
		t.Fatal("失敗的列要合併回傳")
	}
	w.wantErased(free, true)
	w.wantErased(brokenShipTo, false)
	if !strings.Contains(log.String(), brokenShipTo.String()) {
		t.Fatalf("log 要指出是哪一列：%s", log.String())
	}
	for _, secret := range []string{"收件人", "0912345678", "秘密路", "測試路"} {
		if strings.Contains(log.String(), secret) || strings.Contains(err.Error(), secret) {
			t.Fatalf("log 或錯誤帶出明細 %q", secret)
		}
	}
}

func TestDeletingTheConversationErasesTheAddressAndClosesTheQuoteRequest(t *testing.T) {
	w := newQuoteWorld(t)
	shipTo := w.publishedShipTo()
	other := w.shipToRow(w.requestID)
	_, untouched := w.unpublished(w.now)
	w.quote(defaultTerms)
	wantDeadline := twtime.Day(w.now).AddDate(0, 0, 30)
	detail, err := w.procurement.GetSellerPublication(w.ctx, w.storeID, w.publication.ID)
	w.must(err)
	page, err := w.procurement.ListSellerPublications(w.ctx, w.storeID, 0, "")
	w.must(err)
	if !detail.Payload.ResponseDate.Equal(wantDeadline) || len(page.Items) != 1 || !page.Items[0].Payload.ResponseDate.Equal(wantDeadline) {
		t.Fatalf("補上的期限要出現在賣家端：%s %+v", detail.Payload.ResponseDate, page.Items)
	}

	w.must(w.procurement.DeleteConversation(w.ctx, w.buyerID, w.conversationID()))
	w.wantErased(shipTo, true)
	w.wantErased(other, true)
	w.wantErased(untouched, false)

	_, err = w.procurement.UpsertSellerResponseDraft(w.ctx, w.storeID, w.publication.ID, "", procurement.SellerQuoteInput{})
	wantReason(t, err, apperr.ReasonRfqRequestClosed)
	detail, err = w.procurement.GetSellerPublication(w.ctx, w.storeID, w.publication.ID)
	w.must(err)
	page, err = w.procurement.ListSellerPublications(w.ctx, w.storeID, 0, "")
	w.must(err)
	if detail.WriteClosedReason != "REQUEST_CLOSED" || len(page.Items) != 1 || page.Items[0].WriteClosedReason != "REQUEST_CLOSED" {
		t.Fatalf("讀取要同一個原因：%q %+v", detail.WriteClosedReason, page.Items)
	}
}

func TestAnErasedAddressIsMissingFromTheSnapshot(t *testing.T) {
	w := newQuoteWorld(t)
	before, err := w.procurement.GetSnapshot(w.ctx, w.buyerID, w.requestID)
	w.must(err)
	if before.Slots.DeliveryArea == nil || slices.Contains(before.MissingRequired, procurement.SlotKey("DELIVERY_ADDRESS")) {
		t.Fatalf("清除前快照有地區：%+v", before)
	}
	w.erase(w.now.Add(40 * day))
	after, err := w.procurement.GetSnapshot(w.ctx, w.buyerID, w.requestID)
	w.must(err)
	if after.Slots.DeliveryArea != nil || !slices.Contains(after.MissingRequired, procurement.SlotKey("DELIVERY_ADDRESS")) {
		t.Fatalf("清除後快照要缺地址：%+v", after)
	}
}
