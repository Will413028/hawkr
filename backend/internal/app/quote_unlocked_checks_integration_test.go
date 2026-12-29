//go:build integration

package app

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func (w *quoteWorld) waitForLockOn(ctx context.Context, query string, done <-chan error) {
	w.t.Helper()
	for w.count(`pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE '%`+query+`%'`) == 0 {
		select {
		case err := <-done:
			w.t.Fatalf("沒有等 %s 的鎖就結束了：%v", query, err)
		case <-ctx.Done():
			w.t.Fatalf("逾時：沒有卡在 %s", query)
		case <-time.After(5 * time.Millisecond):
		}
	}
}

func TestPreviewQuoteCheckoutDoesNotWaitForTheLocksAcceptTakes(t *testing.T) {
	w := newQuoteWorld(t)
	in := w.quote(defaultTerms)
	preview := procurement.PreviewQuoteCheckoutInput{BuyerID: in.BuyerID, RequestID: in.RequestID, ResponseID: in.ResponseID, ExpectedVersion: in.ExpectedVersion}
	want, err := w.procurement.PreviewQuoteCheckout(w.ctx, preview)
	w.must(err)
	ctx, cancel := context.WithTimeout(w.ctx, 20*time.Second)
	defer cancel()

	held, err := w.d.Pool().Begin(ctx)
	w.must(err)
	defer func() { _ = held.Rollback(context.Background()) }()
	for _, lock := range []struct {
		sql string
		arg any
	}{
		{`SELECT 1 FROM buyer.buyers WHERE buyer_id = $1 FOR UPDATE`, w.buyerID},
		{`SELECT 1 FROM seller.stores WHERE store_id = $1 FOR UPDATE`, w.storeID},
		{`SELECT 1 FROM procurement.seller_responses WHERE id = $1 FOR UPDATE`, in.ResponseID},
		{`SELECT 1 FROM procurement.request_revisions WHERE request_id = $1 FOR UPDATE`, w.requestID},
		{`SELECT 1 FROM procurement.conversations WHERE request_id = $1 FOR UPDATE`, w.requestID},
	} {
		_, err := held.Exec(ctx, lock.sql, lock.arg)
		w.must(err)
	}
	quick, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	got, err := w.procurement.PreviewQuoteCheckout(quick, preview)
	if err != nil {
		t.Fatalf("預覽不該等任何列鎖：%v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("持鎖時的預覽 = %+v，預期 %+v", got, want)
	}
	w.must(held.Rollback(ctx))

	response, err := w.d.Pool().Begin(ctx)
	w.must(err)
	defer func() { _ = response.Rollback(context.Background()) }()
	_, err = response.Exec(ctx, `SELECT 1 FROM procurement.seller_responses WHERE id = $1 FOR NO KEY UPDATE`, in.ResponseID)
	w.must(err)
	accepted := make(chan error, 1)
	go func() {
		_, err := w.procurement.AcceptSellerQuote(ctx, in)
		accepted <- err
	}()
	w.waitForLockOn(ctx, "name: LockSellerResponse :one", accepted)
	w.must(response.Rollback(ctx))
	w.must(<-accepted)
}

func TestASellerQuoteCommittedAsItsStoreIsSuspendedCannotBeAccepted(t *testing.T) {
	w := newQuoteWorld(t)
	in := w.quote(defaultTerms)
	ctx, cancel := context.WithTimeout(w.ctx, 30*time.Second)
	defer cancel()
	handling := defaultTerms.handlingDays
	revise := func(expected string) (int32, error) {
		out, err := w.procurement.SubmitSellerResponse(ctx, procurement.SubmitSellerResponseInput{
			StoreID: w.storeID, PublicationID: w.publication.ID, ClientRequestID: uuid.NewV7(), ExpectedPublicationVersion: "1",
			ExpectedResponseVersion: expected, ExpectedSellerFacingHash: w.publication.SellerFacingHash,
			Quote: procurement.SellerQuoteInput{
				ResponseType: "MANUAL_QUOTE", OfferedQuantity: 3, Currency: "TWD", GoodsAmount: 500, ShippingAmount: 60, TotalAmount: 560, HandlingDays: &handling, ValidDays: 7,
			},
		})
		return out.Version, err
	}

	held, err := w.d.Pool().Begin(ctx)
	w.must(err)
	defer func() { _ = held.Rollback(context.Background()) }()
	_, err = held.Exec(ctx, `SELECT 1 FROM procurement.seller_responses WHERE id = $1 FOR UPDATE`, in.ResponseID)
	w.must(err)
	var version int32
	revised := make(chan error, 1)
	go func() {
		v, err := revise("1")
		version = v
		revised <- err
	}()
	w.waitForLockOn(ctx, "name: LockSellerResponseForStore", revised)

	suspending, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	if _, err := moderationOf(w.modules.all).CreateMeasure(suspending, w.suspension()); err != nil {
		t.Fatalf("停權不該等回價的交易：%v", err)
	}
	w.must(held.Rollback(ctx))
	if err := <-revised; err != nil {
		t.Fatalf("能力檢查通過後才停權，回價要照常提交：%v", err)
	}

	in.ExpectedVersion = version
	_, err = w.procurement.AcceptSellerQuote(ctx, in)
	wantReason(t, err, apperr.ReasonRfqStoreNotOpen)
	w.wantNothingCreated()
	_, err = revise("2")
	var refused *apperr.Error
	if !errors.As(err, &refused) || refused.Kind() != apperr.KindPermissionDenied || refused.Reason != apperr.ReasonSellerSuspended {
		t.Fatalf("停權後回價要 PERMISSION_DENIED SELLER_SUSPENDED，得到 %v", err)
	}
}
