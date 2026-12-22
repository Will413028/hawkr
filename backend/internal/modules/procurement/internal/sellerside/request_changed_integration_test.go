//go:build integration

package sellerside_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/quote"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func (f *fixture) sellerReasons() (string, string) {
	f.t.Helper()
	ctx := context.Background()
	page, err := f.service().List(ctx, invitedStore, 0, "")
	must(f.t, err)
	detail, err := f.service().Get(ctx, invitedStore, f.publication)
	must(f.t, err)
	return page.Items[0].WriteClosedReason, detail.WriteClosedReason
}

func (f *fixture) buyerAcceptability() string {
	f.t.Helper()
	page, err := f.buyerQuotes().List(context.Background(), quote.ListInput{BuyerID: f.buyer, RequestID: f.request, PublicationID: f.publication})
	must(f.t, err)
	return page.Responses[0].Acceptability
}

func TestAChangedRequestClosesSellerWritesUntilTheContentIsRestored(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	svc := f.service()
	v := f.submit(invitedStore, "", f.validQuote())
	before, err := svc.Get(ctx, invitedStore, f.publication)
	must(t, err)

	moved, original := f.newShipTo("秘密路一段100號"), f.shipTo
	f.shipTo = moved
	f.revise(func(*store.InsertRevisionParams) {})

	list, detail := f.sellerReasons()
	if list != model.WriteClosedRequestChanged || detail != model.WriteClosedRequestChanged {
		t.Fatalf("清單 %q、詳情 %q", list, detail)
	}
	if got := f.buyerAcceptability(); got != model.AcceptabilityRequestChanged {
		t.Fatalf("買家列表 = %s", got)
	}
	after, err := svc.Get(ctx, invitedStore, f.publication)
	must(t, err)
	if !reflect.DeepEqual(after.Payload, before.Payload) || after.Summary.SellerFacingHash != before.Summary.SellerFacingHash {
		t.Fatalf("賣家看到的內容要仍是發布當時的：%+v", after.Payload)
	}
	_, err = svc.UpsertDraft(ctx, invitedStore, f.publication, "", f.validQuote())
	wantClosed(t, err, apperr.ReasonRfqRequestChanged)
	_, err = svc.Submit(ctx, f.submitIn(invitedStore, uuid.NewV7(), "1", f.validQuote()))
	wantClosed(t, err, apperr.ReasonRfqRequestChanged)

	f.shipTo = original
	f.revise(func(*store.InsertRevisionParams) {})
	if list, detail := f.sellerReasons(); list != "" || detail != "" {
		t.Fatalf("恢復後清單 %q、詳情 %q", list, detail)
	}
	if got := f.buyerAcceptability(); got != model.AcceptabilityAcceptable {
		t.Fatalf("恢復後買家列表 = %s", got)
	}
	_, err = svc.UpsertDraft(ctx, invitedStore, f.publication, "", f.validQuote())
	must(t, err)
	f.submit(invitedStore, "1", f.validQuote())
	_, err = svc.Withdraw(ctx, invitedStore, f.publication, v.ResponseID, "2", "")
	must(t, err)
}

func TestAWithdrawnQuoteStaysWithdrawnWhenTheRequestIsRestored(t *testing.T) {
	f := newFixture(t)
	v := f.submit(invitedStore, "", f.validQuote())
	moved, original := f.newShipTo("秘密路一段100號"), f.shipTo
	f.shipTo = moved
	f.revise(func(*store.InsertRevisionParams) {})
	_, err := f.service().Withdraw(t.Context(), invitedStore, f.publication, v.ResponseID, "1", "")
	must(t, err)
	f.shipTo = original
	f.revise(func(*store.InsertRevisionParams) {})
	if got := f.buyerAcceptability(); got != model.AcceptabilityWithdrawn {
		t.Fatalf("恢復後買家列表 = %s", got)
	}
}

func TestDecliningStaysPossibleAfterTheRequestChanged(t *testing.T) {
	f := newFixture(t)
	f.revise(func(p *store.InsertRevisionParams) { p.Unit = nil })
	if list, detail := f.sellerReasons(); list != model.WriteClosedRequestChanged || detail != model.WriteClosedRequestChanged {
		t.Fatalf("缺單位：清單 %q、詳情 %q", list, detail)
	}
	got, err := f.service().Decline(t.Context(), invitedStore, f.publication, "")
	must(t, err)
	if got.WriteClosedReason != model.WriteClosedDeclined {
		t.Fatalf("婉拒結果 = %+v", got)
	}
}

func TestAnActiveAcceptanceOutranksAChangedRequest(t *testing.T) {
	f := newFixture(t)
	v := f.submit(invitedStore, "", f.validQuote())
	_, err := f.buyerQuotes().Accept(t.Context(), quote.AcceptInput{
		BuyerID: f.buyer, RequestID: f.request, ClientRequestID: uuid.NewV7(), ResponseID: v.ResponseID, ExpectedVersion: 1, ExpectedSellerFacingHash: f.hash,
	})
	must(t, err)
	f.revise(func(p *store.InsertRevisionParams) { p.Quantity = ptr(int32(9)) })
	if list, detail := f.sellerReasons(); list != model.WriteClosedActiveAcceptance || detail != model.WriteClosedActiveAcceptance {
		t.Fatalf("清單 %q、詳情 %q", list, detail)
	}
	_, err = f.service().UpsertDraft(t.Context(), invitedStore, f.publication, "", f.validQuote())
	wantClosed(t, err, apperr.ReasonRfqCheckoutAlreadyActive)
}

func TestTheDatabaseRejectsHandlingDaysOutsideTheRange(t *testing.T) {
	f := newFixture(t)
	f.submit(invitedStore, "", f.validQuote())
	for _, days := range []int{0, 31} {
		_, err := f.d.Pool().Exec(t.Context(), `UPDATE procurement.seller_response_versions SET handling_days = $1`, days)
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "23514" || pg.ConstraintName != "seller_response_versions_handling_days_check" {
			t.Errorf("處理天數 %d：%v", days, err)
		}
	}
	for _, days := range []int{1, 30} {
		f.exec(`UPDATE procurement.seller_response_versions SET handling_days = $1`, days)
	}
}
