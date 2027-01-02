//go:build integration

package quote_test

import (
	"testing"
	"time"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/quote"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *fixture) checkoutIn(response ids.SellerResponseID, version int32) quote.CheckoutInput {
	return quote.CheckoutInput{BuyerID: f.buyer, RequestID: f.request, ResponseID: response, ExpectedVersion: version}
}

func TestPreviewCheckoutShowsTheQuoteThatAcceptWouldOrder(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400, quantity: 3})
	c, err := f.service().PreviewCheckout(t.Context(), f.checkoutIn(r, 1))
	must(t, err)
	if c.Acceptability != model.AcceptabilityAcceptable || c.StoreID != idfixture.Store(11) || c.Item != "帆布袋" || c.Quantity != 3 || c.Unit != "PIECE" ||
		c.GoodsAmount != 400 || c.ShippingAmount != 10 || c.TotalAmount != 410 || c.HandlingDays != 3 || c.Version != 1 ||
		c.SellerFacingHash != f.hash || c.DeliveryArea.Locality != "63000020" || !c.ValidUntil.Equal(start.Add(72*time.Hour)) {
		t.Fatalf("預覽 = %+v", c)
	}
	f.noAcceptance()
	a, err := f.service().Accept(t.Context(), f.acceptIn(r, 1))
	must(t, err)
	if a.AcceptedDealPrice != c.TotalAmount {
		t.Fatalf("接受價 %d 要等於預覽總額 %d", a.AcceptedDealPrice, c.TotalAmount)
	}
}

func TestPreviewCheckoutAgreesWithAcceptWhenTheQuoteCannotBeAccepted(t *testing.T) {
	for name, c := range map[string]struct {
		arrange       func(*fixture, ids.SellerResponseID)
		acceptability string
		refused       func(*testing.T, error)
	}{
		"過期": {
			func(f *fixture, _ ids.SellerResponseID) { f.now = start.Add(96 * time.Hour) }, model.AcceptabilityExpired,
			func(t *testing.T, err error) { _ = wantPrecondition(t, err, apperr.ReasonRfqResponseExpired) },
		},
		"撤回": {
			func(f *fixture, r ids.SellerResponseID) {
				f.exec(`UPDATE procurement.seller_responses SET withdrawn_version = 1, withdrawn_at = $2 WHERE id = $1`, r, start)
			}, model.AcceptabilityWithdrawn,
			func(t *testing.T, err error) { wantConflict(t, err, quote.TargetSellerResponse) },
		},
		"有新版本": {
			func(f *fixture, r ids.SellerResponseID) {
				f.exec(`UPDATE procurement.seller_responses SET latest_version = 2 WHERE id = $1`, r)
			}, model.AcceptabilitySuperseded,
			func(t *testing.T, err error) { wantConflict(t, err, quote.TargetSellerResponse) },
		},
		"規格改了": {
			func(f *fixture, _ ids.SellerResponseID) {
				f.revise(func(p *store.InsertRevisionParams) { p.Spec = ptr("黑色") })
			}, model.AcceptabilityRequestChanged,
			func(t *testing.T, err error) { wantConflict(t, err, quote.TargetPublication) },
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
			c.arrange(f, r)
			preview, err := f.service().PreviewCheckout(t.Context(), f.checkoutIn(r, 1))
			must(t, err)
			if preview.Acceptability != c.acceptability || preview.TotalAmount != 410 {
				t.Fatalf("不能接受時仍回內容與原因：%+v", preview)
			}
			_, err = f.service().Accept(t.Context(), f.acceptIn(r, 1))
			c.refused(t, err)
			f.noAcceptance()
		})
	}
}

func TestPreviewCheckoutIsNotFoundWhereAcceptIs(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	foreign := f.checkoutIn(r, 1)
	foreign.BuyerID = ids.From[ids.BuyerID](uuid.NewV7())
	_, err := f.service().PreviewCheckout(t.Context(), foreign)
	wantKind(t, err, apperr.KindNotFound)
	_, err = f.service().PreviewCheckout(t.Context(), f.checkoutIn(ids.New[ids.SellerResponseID](uuid.NewV7), 1))
	wantKind(t, err, apperr.KindNotFound)
	_, err = f.service().PreviewCheckout(t.Context(), f.checkoutIn(r, 2))
	wantKind(t, err, apperr.KindNotFound)

	f.exec(`UPDATE procurement.conversations SET deleted_at = $1 WHERE request_id = $2`, start, f.request)
	_, err = f.service().PreviewCheckout(t.Context(), f.checkoutIn(r, 1))
	wantKind(t, err, apperr.KindNotFound)
	_, err = f.service().Accept(t.Context(), f.acceptIn(r, 1))
	wantKind(t, err, apperr.KindNotFound)
}

func TestListAndPreviewJudgeADeclinedAndExpiredQuoteTheSameWay(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400, quantity: 3, validUntil: start.Add(-time.Hour)})
	f.exec(`UPDATE procurement.seller_responses SET write_closed_at = $2, write_closed_reason = 'DECLINED' WHERE id = $1`, r, start)
	listed, err := f.service().List(t.Context(), f.listIn())
	must(t, err)
	preview, err := f.service().PreviewCheckout(t.Context(), f.checkoutIn(r, 1))
	must(t, err)
	if len(listed.Responses) != 1 || listed.Responses[0].Acceptability != preview.Acceptability || preview.Acceptability != model.AcceptabilityIneligible {
		t.Fatalf("列表 = %+v 預覽 = %s", listed.Responses, preview.Acceptability)
	}
}
