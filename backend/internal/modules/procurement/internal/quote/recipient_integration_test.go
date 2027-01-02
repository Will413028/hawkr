//go:build integration

package quote_test

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/quote"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/retention"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type spyOrders struct {
	placed []ordering.AcceptanceOrderInput
	before func()
}

func (o *spyOrders) CreateFromAcceptance(_ context.Context, in ordering.AcceptanceOrderInput) (ordering.AcceptanceOrderResult, error) {
	o.placed = append(o.placed, in)
	if o.before != nil {
		o.before()
	}
	return ordering.AcceptanceOrderResult{OrderNo: orderNoOf(in.AcceptanceID), PayableAmount: in.DealPrice, PaymentDueAt: in.AcceptedAt.Add(30 * time.Minute)}, nil
}

func (f *fixture) serviceWith(orders quote.Orders) quote.Service {
	s := f.service()
	s.Orders = orders
	return s
}

func TestAcceptRefusesADestinationOutsideThePublishedArea(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	for name, area := range map[string][2]string{"同縣市別的行政區": {"63000", "63000030"}, "別的縣市": {"66000", "66000060"}} {
		in := f.acceptIn(r, 1)
		in.Recipient.Destination.AdministrativeArea, in.Recipient.Destination.Locality = area[0], area[1]
		orders := &spyOrders{}
		_, err := f.serviceWith(orders).Accept(t.Context(), in)
		_ = wantPrecondition(t, err, apperr.ReasonRfqDestinationMismatch)
		if len(orders.placed) != 0 {
			t.Fatalf("%s：地區不符不該建單：%+v", name, orders.placed)
		}
		f.noAcceptance()
	}
}

func TestAcceptRejectsEveryInvalidRecipientFieldWithoutPlacingAnOrder(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	for field, edit := range map[string]func(*ordering.ShippingRecipient){
		"receiver_name":                   func(x *ordering.ShippingRecipient) { x.ReceiverName = " " },
		"receiver_phone":                  func(x *ordering.ShippingRecipient) { x.ReceiverPhone = "abc" },
		"destination.region_code":         func(x *ordering.ShippingRecipient) { x.Destination.RegionCode = "JP" },
		"destination.administrative_area": func(x *ordering.ShippingRecipient) { x.Destination.AdministrativeArea = "00000" },
		"destination.locality":            func(x *ordering.ShippingRecipient) { x.Destination.Locality = "66000060" },
		"destination.address_lines":       func(x *ordering.ShippingRecipient) { x.Destination.Lines = nil },
		"destination.address_lines[0]":    func(x *ordering.ShippingRecipient) { x.Destination.Lines = []string{strings.Repeat("路", 256)} },
	} {
		in := f.acceptIn(r, 1)
		edit(&in.Recipient)
		orders := &spyOrders{}
		_, err := f.serviceWith(orders).Accept(t.Context(), in)
		wantInvalid(t, err, field)
		if len(orders.placed) != 0 {
			t.Fatalf("%s 不合法不該建單", field)
		}
	}
	long := f.acceptIn(r, 1)
	long.Recipient.ReceiverName = strings.Repeat("名", ordering.MaxReceiverNameRunes+1)
	_, err := f.service().Accept(t.Context(), long)
	wantInvalid(t, err, "receiver_name")
	f.noAcceptance()
}

func TestAcceptHandsTheNormalizedRecipientToOrderingAndStoresOnlyItsDigest(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	in := f.acceptIn(r, 1)
	in.Recipient.ReceiverName = "  收件人甲 "
	in.Recipient.Destination.Lines = []string{" 秘密路一段99號 "}
	orders := &spyOrders{}
	first, err := f.serviceWith(orders).Accept(t.Context(), in)
	must(t, err)
	got := orders.placed[0].Recipient
	if got.ReceiverName != "收件人甲" || got.Destination.Lines[0] != "秘密路一段99號" || got.Destination.PostalCode == "" {
		t.Fatalf("收件資料 = %+v", got)
	}
	if n := f.count("procurement.buyer_quote_acceptances WHERE id = $1 AND octet_length(request_hash) = 32", first.ID); n != 1 {
		t.Fatal("接受單要存 32 bytes 的請求摘要")
	}
	again := f.acceptIn(r, 1)
	again.ClientRequestID = in.ClientRequestID
	replayed, err := f.serviceWith(orders).Accept(t.Context(), again)
	must(t, err)
	if !replayed.Replayed || replayed.ID != first.ID || len(orders.placed) != 1 {
		t.Fatalf("正規化後相同的重送要回第一次的結果：%+v", replayed)
	}
}

func TestErasingABuyerClearsTheAcceptanceDigest(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	a, err := f.service().Accept(t.Context(), f.acceptIn(r, 1))
	must(t, err)
	must(t, retention.New(retention.Deps{Logger: slog.New(slog.DiscardHandler), Preservation: preservation.New(preservation.Deps{DB: f.d, Now: func() time.Time { return f.now }}), DB: f.d, Media: mediatest.NewFake(), Now: func() time.Time { return f.now }, Parties: partyfixture.Each(func(_ context.Context, id ids.BuyerID) (ids.AccountID, error) {
		return idfixture.Account(idfixture.Number(idfixture.Offset(id.UUID(), int64(1000)))), nil
	}, func(_ context.Context, id ids.StoreID) (ids.AccountID, error) {
		return idfixture.Account(idfixture.Number(idfixture.OffsetStore(id, int64(2000)).UUID())), nil
	})}).Erase(t.Context(), f.buyer))
	if n := f.count("procurement.buyer_quote_acceptances WHERE id = $1 AND buyer_id IS NULL AND request_hash IS NULL", a.ID); n != 1 {
		t.Fatal("刪除帳號後接受單的摘要要清除")
	}
}

func TestAcceptAndListRefuseARequestWhoseConversationWasDeleted(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	f.exec(`UPDATE procurement.conversations SET deleted_at = $2 WHERE request_id = $1`, f.request, start)
	_, err := f.service().Accept(t.Context(), f.acceptIn(r, 1))
	wantKind(t, err, apperr.KindNotFound)
	_, err = f.service().List(t.Context(), f.listIn())
	wantKind(t, err, apperr.KindNotFound)
	f.noAcceptance()
}

func (f *fixture) waitForLockWaiter(ctx context.Context, query string, done <-chan error, release func()) {
	t := f.t
	t.Helper()
	for f.count(`pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE $1`, "%"+query+"%") == 0 {
		select {
		case err := <-done:
			release()
			t.Fatalf("沒有等鎖就結束了：%v", err)
		case <-ctx.Done():
			release()
			t.Fatal("逾時：沒有卡在鎖上")
		case <-time.After(5 * time.Millisecond):
		}
	}
}

func TestAcceptWaitsForAConcurrentConversationDeletionAndThenRefuses(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	held, release := make(chan struct{}), make(chan struct{})
	deleted := make(chan error, 1)
	go func() {
		deleted <- f.d.InTx(ctx, func(ctx context.Context) error {
			if _, err := f.d.Conn(ctx).Exec(ctx, `UPDATE procurement.conversations SET deleted_at = $2 WHERE request_id = $1`, f.request, start); err != nil {
				return err
			}
			close(held)
			<-release
			return nil
		})
	}()
	select {
	case <-held:
	case err := <-deleted:
		t.Fatalf("刪除交易沒有走到持鎖：%v", err)
	}
	in := f.acceptIn(r, 1)
	accepted := make(chan error, 1)
	go func() {
		_, err := f.service().Accept(ctx, in)
		accepted <- err
	}()
	f.waitForLockWaiter(ctx, "LockRequestConversationDeleted", accepted, func() { close(release) })
	close(release)
	must(t, <-deleted)
	wantKind(t, <-accepted, apperr.KindNotFound)
	f.noAcceptance()
}

func TestConversationDeletionWaitsForAnInFlightAcceptance(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	held, release := make(chan struct{}), make(chan struct{})
	orders := &spyOrders{before: func() {
		close(held)
		<-release
	}}
	in := f.acceptIn(r, 1)
	accepted := make(chan error, 1)
	go func() {
		_, err := f.serviceWith(orders).Accept(ctx, in)
		accepted <- err
	}()
	select {
	case <-held:
	case err := <-accepted:
		t.Fatalf("接受沒有走到建單：%v", err)
	}
	owner := f.buyer
	deleted := make(chan error, 1)
	go func() {
		conv, err := store.New(f.d.Conn(ctx)).GetConversationByRequest(ctx, store.GetConversationByRequestParams{RequestID: f.request, BuyerID: owner})
		if err == nil {
			at := start
			_, err = store.New(f.d.Conn(ctx)).SoftDeleteConversation(ctx, store.SoftDeleteConversationParams{ID: conv.ID, BuyerID: owner, Now: &at})
		}
		deleted <- err
	}()
	f.waitForLockWaiter(ctx, "SoftDeleteConversation", deleted, func() { close(release) })
	close(release)
	must(t, <-accepted)
	must(t, <-deleted)
}

func TestAcceptReusingAKeyAcrossRequestsAtTheSameTimeIsAContentMismatch(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	g := f.sibling(f.buyer)
	other := g.respond(g.publication, idfixture.Store(12), version{goods: 400})
	key := uuid.NewV7()
	in := f.acceptIn(r, 1)
	in.ClientRequestID = key
	competing := g.acceptIn(other, 1)
	competing.ClientRequestID = key
	orders := &spyOrders{before: func() {
		_, err := g.service().Accept(context.Background(), competing)
		must(t, err)
	}}
	_, err := f.serviceWith(orders).Accept(t.Context(), in)
	wantInvalid(t, err, "client_request_id")
	if n := f.count("procurement.buyer_quote_acceptances"); n != 1 {
		t.Fatalf("只該有一張接受單：%d", n)
	}
}
