//go:build integration

package quote_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/quote"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *fixture) noAcceptance() {
	f.t.Helper()
	if n := f.count("procurement.buyer_quote_acceptances"); n != 0 {
		f.t.Fatalf("失敗的接受不該留下接受單：%d", n)
	}
}

func TestAcceptFreezesThePriceAndRecordsTheOrderInTheSameTransaction(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	in := f.acceptIn(r, 1)
	a, err := f.service().Accept(t.Context(), in)
	must(t, err)
	if a.Replayed || a.SellerResponseID != r || a.Version != 1 || a.AcceptedDealPrice != 410 || !a.AcceptedAt.Equal(start) || a.OrderNo != orderNoOf(a.ID) || a.PaymentDeadline == nil || !a.PaymentDeadline.Equal(start.Add(30*time.Minute)) {
		t.Fatalf("回應 = %+v", a)
	}
	var goods, shipping, price int64
	var state, sellerHash, payloadHash, orderNo string
	var storeID ids.StoreID
	must(t, f.d.Pool().QueryRow(t.Context(), `SELECT goods_amount, shipping_amount, accepted_deal_price, state, seller_facing_hash, seller_response_payload_hash, store_id, order_no
		FROM procurement.buyer_quote_acceptances WHERE id = $1`, a.ID).Scan(&goods, &shipping, &price, &state, &sellerHash, &payloadHash, &storeID, &orderNo))
	if goods != 400 || shipping != 10 || price != 410 || state != "ACTIVE" || sellerHash != f.hash || len(payloadHash) != 64 || storeID != idfixture.Store(11) || orderNo != a.OrderNo {
		t.Fatalf("接受單 = %d %d %d %s %s %s %s %s", goods, shipping, price, state, sellerHash, payloadHash, storeID, orderNo)
	}
}

func TestAcceptReplayReturnsTheFirstAcceptanceAndItsOrderEvenAfterCancellation(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	in := f.acceptIn(r, 1)
	first, err := f.service().Accept(t.Context(), in)
	must(t, err)
	must(t, f.service().OnOrderCancelled(t.Context(), ordering.OrderCancelled{OrderNo: first.OrderNo}))

	f.now = start.Add(48 * time.Hour)
	again, err := f.service().Accept(t.Context(), in)
	must(t, err)
	if !again.Replayed || again.ID != first.ID || again.OrderNo != first.OrderNo || again.PaymentDeadline == nil || !again.PaymentDeadline.Equal(*first.PaymentDeadline) {
		t.Fatalf("重送 = %+v", again)
	}
	if f.count("procurement.buyer_quote_acceptances") != 1 {
		t.Fatal("重送不該多一筆接受單")
	}
}

func TestAcceptReplayWithDifferentContentIsRejected(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400}, version{goods: 410})
	g := f.respond(f.publication, idfixture.Store(12), version{goods: 400})
	in := f.acceptIn(r, 2)
	_, err := f.service().Accept(t.Context(), in)
	must(t, err)
	for _, edit := range map[string]func(*quote.AcceptInput){
		"版本":   func(i *quote.AcceptInput) { i.ExpectedVersion = 1 },
		"回價":   func(i *quote.AcceptInput) { i.ResponseID = g },
		"hash": func(i *quote.AcceptInput) { i.ExpectedSellerFacingHash = "other" },
		"需求":   func(i *quote.AcceptInput) { i.RequestID = ids.New[ids.ProcurementRequestID](uuid.NewV7) },
		"收件人":  func(i *quote.AcceptInput) { i.Recipient.ReceiverName = "收件人乙" },
		"電話":   func(i *quote.AcceptInput) { i.Recipient.ReceiverPhone = "0922222222" },
		"地址":   func(i *quote.AcceptInput) { i.Recipient.Destination.Lines = []string{"秘密路一段100號"} },
		"地區": func(i *quote.AcceptInput) {
			i.Recipient.Destination.Locality = "63000030"
		},
	} {
		changed := in
		edit(&changed)
		_, err := f.service().Accept(t.Context(), changed)
		wantInvalid(t, err, "client_request_id")
	}
	if f.count("procurement.buyer_quote_acceptances") != 1 {
		t.Fatal("內容不同的重送不該寫入")
	}
}

func TestAcceptRejectsAnExpiredVersion(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400, validUntil: start.Add(-time.Second)})
	_, err := f.service().Accept(t.Context(), f.acceptIn(r, 1))
	_ = wantPrecondition(t, err, apperr.ReasonRfqResponseExpired)
	f.noAcceptance()
	on := f.respond(f.publication, idfixture.Store(12), version{goods: 400, validUntil: start})
	_, err = f.service().Accept(t.Context(), f.acceptIn(on, 1))
	must(t, err)
}

func TestAcceptRejectsAWithdrawnVersion(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	f.exec(`UPDATE procurement.seller_responses SET withdrawn_version = 1, withdrawn_at = $2 WHERE id = $1`, r, start)
	_, err := f.service().Accept(t.Context(), f.acceptIn(r, 1))
	wantConflict(t, err, quote.TargetSellerResponse)
	f.noAcceptance()
}

func TestAcceptRejectsAVersionThatIsNoLongerTheLatest(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400}, version{goods: 380})
	_, err := f.service().Accept(t.Context(), f.acceptIn(r, 1))
	wantConflict(t, err, quote.TargetSellerResponse)
	f.noAcceptance()
	_, err = f.service().Accept(t.Context(), f.acceptIn(r, 3))
	wantConflict(t, err, quote.TargetSellerResponse)
	f.noAcceptance()
}

func TestAcceptRejectsWhenTheSellerStoppedWriting(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	f.exec(`UPDATE procurement.seller_responses SET write_closed_at = $2, write_closed_reason = 'DECLINED' WHERE id = $1`, r, start)
	_, err := f.service().Accept(t.Context(), f.acceptIn(r, 1))
	_ = wantPrecondition(t, err, apperr.ReasonRfqDeclinedBySeller)
	f.noAcceptance()
}

func TestAcceptComparesTheHashRecomputedFromTheFrozenPublication(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	for name, hash := range map[string]string{"別的值": "0000", "大寫": strings.ToUpper(f.hash), "前後多空白": " " + f.hash} {
		in := f.acceptIn(r, 1)
		in.ExpectedSellerFacingHash = hash
		_, err := f.service().Accept(t.Context(), in)
		if apperr.KindOf(err) != apperr.KindVersionConflict {
			t.Fatalf("%s：%v", name, err)
		}
		wantConflict(t, err, quote.TargetPublication)
	}
	f.noAcceptance()

	f.revise(func(p *store.InsertRevisionParams) { p.Quantity = ptr(int32(5)) })
	_, newHash := f.publish()
	if newHash == f.hash {
		t.Fatal("需求內容不同，兩次發布的 hash 要不同")
	}
	in := f.acceptIn(r, 1)
	in.ExpectedSellerFacingHash = newHash
	_, err := f.service().Accept(t.Context(), in)
	wantConflict(t, err, quote.TargetPublication)
	f.noAcceptance()
	_, err = f.service().Accept(t.Context(), f.acceptIn(r, 1))
	wantConflict(t, err, quote.TargetPublication)
	f.noAcceptance()
	f.revise(func(*store.InsertRevisionParams) {})
	a, err := f.service().Accept(t.Context(), f.acceptIn(r, 1))
	must(t, err)
	if a.AcceptedDealPrice != 410 {
		t.Fatalf("%+v", a)
	}
}

func TestAcceptLiveLockCollisionReportsTheCheckoutAndItsOrder(t *testing.T) {
	f := newFixture(t)
	a := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	b := f.respond(f.publication, idfixture.Store(12), version{goods: 380})
	first, err := f.service().Accept(t.Context(), f.acceptIn(a, 1))
	must(t, err)

	_, err = f.service().Accept(t.Context(), f.acceptIn(b, 1))
	ae := wantPrecondition(t, err, apperr.ReasonRfqCheckoutAlreadyActive)
	if ae.Metadata["orderNo"] != first.OrderNo {
		t.Fatalf("orderNo = %v", ae.Metadata)
	}
	if f.count("procurement.buyer_quote_acceptances") != 1 {
		t.Fatal("撞 live 鎖的接受不該留下接受單")
	}

	must(t, f.service().OnOrderCancelled(t.Context(), ordering.OrderCancelled{OrderNo: "O-someone-else"}))
	_, err = f.service().Accept(t.Context(), f.acceptIn(b, 1))
	_ = wantPrecondition(t, err, apperr.ReasonRfqCheckoutAlreadyActive)

	must(t, f.service().OnOrderCancelled(t.Context(), ordering.OrderCancelled{OrderNo: first.OrderNo}))
	var state string
	must(t, f.d.Pool().QueryRow(t.Context(), `SELECT state FROM procurement.buyer_quote_acceptances WHERE id = $1`, first.ID).Scan(&state))
	if state != "CANCELLED" {
		t.Fatalf("state = %s", state)
	}
	second, err := f.service().Accept(t.Context(), f.acceptIn(a, 1))
	must(t, err)
	if second.ID == first.ID || second.OrderNo == first.OrderNo {
		t.Fatalf("%+v", second)
	}
}

func TestAcceptChecksOwnership(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	g := f.sibling(idfixture.Buyer(2))
	theirs := g.respond(g.publication, idfixture.Store(21), version{goods: 400})

	in := f.acceptIn(r, 1)
	in.BuyerID = idfixture.Buyer(99)
	_, err := f.service().Accept(t.Context(), in)
	wantKind(t, err, apperr.KindNotFound)
	_, err = f.service().Accept(t.Context(), f.acceptIn(theirs, 1))
	wantKind(t, err, apperr.KindNotFound)
	in = f.acceptIn(r, 1)
	in.RequestID = g.request
	_, err = f.service().Accept(t.Context(), in)
	wantKind(t, err, apperr.KindNotFound)
	_, err = f.service().Accept(t.Context(), f.acceptIn(ids.New[ids.SellerResponseID](uuid.NewV7), 1))
	wantKind(t, err, apperr.KindNotFound)
	f.noAcceptance()
}

func TestAcceptValidatesRequiredInputsBeforeTouchingTheDatabase(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	for _, v := range []int32{0, -1} {
		_, err := f.service().Accept(t.Context(), f.acceptIn(r, v))
		wantInvalid(t, err, "expected_seller_response_version")
	}
	in := f.acceptIn(r, 1)
	in.ExpectedSellerFacingHash = ""
	_, err := f.service().Accept(t.Context(), in)
	wantInvalid(t, err, "expected_seller_facing_hash")
	f.noAcceptance()
}

func TestAcceptRollsBackWhenTheOrderCannotBeCreated(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	svc := f.service()
	svc.Orders = fakeOrders{err: context.DeadlineExceeded}
	if _, err := svc.Accept(t.Context(), f.acceptIn(r, 1)); err == nil {
		t.Fatal("建單失敗要回錯誤")
	}
	f.noAcceptance()
	if _, err := f.service().Accept(t.Context(), f.acceptIn(r, 1)); err != nil {
		t.Fatal(err)
	}
}

func TestAcceptRequiresItsPorts(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	for name, strip := range map[string]func(*quote.Service){
		"buyers": func(s *quote.Service) { s.Buyers = nil },
		"stores": func(s *quote.Service) { s.Stores = nil },
		"orders": func(s *quote.Service) { s.Orders = nil },
	} {
		svc := f.service()
		strip(&svc)
		if _, err := svc.Accept(t.Context(), f.acceptIn(r, 1)); err == nil {
			t.Fatalf("少了 %s 是組裝錯誤", name)
		}
	}
	f.noAcceptance()
}

func TestARestrictedBuyerReplaysAnAcceptanceAndCannotAcceptAnother(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	restricted := f.service()
	restricted.Buyers = fakeParties{restricted: apperr.DeveloperOnly(apperr.KindPermissionDenied, "restricted").WithReason(apperr.ReasonBuyerRestricted)}
	_, err := restricted.Accept(t.Context(), f.acceptIn(r, 1))
	wantKind(t, err, apperr.KindPermissionDenied)
	f.noAcceptance()

	in := f.acceptIn(r, 1)
	first, err := f.service().Accept(t.Context(), in)
	must(t, err)
	again, err := restricted.Accept(t.Context(), in)
	must(t, err)
	if !again.Replayed || again.ID != first.ID || again.OrderNo != first.OrderNo {
		t.Fatalf("受限買家重送要回原結果：%+v", again)
	}
	must(t, f.service().OnOrderCancelled(t.Context(), ordering.OrderCancelled{OrderNo: first.OrderNo}))
	_, err = restricted.Accept(t.Context(), f.acceptIn(r, 1))
	wantKind(t, err, apperr.KindPermissionDenied)
	if n := f.count("procurement.buyer_quote_acceptances"); n != 1 {
		t.Fatalf("被拒的接受留下了紀錄：%d", n)
	}
}
