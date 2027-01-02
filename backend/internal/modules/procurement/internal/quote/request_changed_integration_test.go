//go:build integration

package quote_test

import (
	"context"
	"errors"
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

func (f *fixture) acceptability(response ids.SellerResponseID) string {
	f.t.Helper()
	page, err := f.service().List(context.Background(), f.listIn())
	must(f.t, err)
	return byID(page.Responses)[response].Acceptability
}

func (f *fixture) wantOutdated(response ids.SellerResponseID) {
	f.t.Helper()
	if got := f.acceptability(response); got != model.AcceptabilityRequestChanged {
		f.t.Fatalf("買家列表要標需求已變更，得到 %s", got)
	}
	_, err := f.service().Accept(context.Background(), f.acceptIn(response, 1))
	wantConflict(f.t, err, quote.TargetPublication)
	f.noAcceptance()
}

func (f *fixture) wantAcceptable(response ids.SellerResponseID) {
	f.t.Helper()
	if got := f.acceptability(response); got != model.AcceptabilityAcceptable {
		f.t.Fatalf("買家列表要可接受，得到 %s", got)
	}
	_, err := f.service().Accept(context.Background(), f.acceptIn(response, 1))
	must(f.t, err)
}

func TestAcceptRefusesAQuoteAfterTheAreaMovedWithinTheSameCity(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	f.revise(func(p *store.InsertRevisionParams) { p.Locality = ptr("63000030") })
	f.wantOutdated(r)
}

func TestAcceptAllowsAQuoteAfterOnlyTheBudgetChanged(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	f.revise(func(p *store.InsertRevisionParams) { p.BudgetPerUnit, p.Currency = ptr(int64(90)), ptr("TWD") })
	f.wantAcceptable(r)
}

func TestAcceptRefusesAQuoteAfterTheSpecChanged(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	f.revise(func(p *store.InsertRevisionParams) { p.Spec = ptr("黑色") })
	f.wantOutdated(r)
}

func TestAcceptRefusesAClearedCategoryUntilTheSameOneIsChosenAgain(t *testing.T) {
	f := newFixture(t)
	category := ids.New[ids.CategoryID](uuid.NewV7)
	resolved := func(p *store.InsertRevisionParams) {
		p.ItemResolutionKind, p.ItemResolutionLabel, p.ItemResolutionCategoryID = ptr("CATEGORY_CONFIRMED"), ptr("葉菜類"), &category
	}
	f.revise(resolved)
	f.publication, f.hash = f.publish()
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	f.revise(func(*store.InsertRevisionParams) {})
	f.wantOutdated(r)
	f.revise(resolved)
	f.wantAcceptable(r)
}

func TestARevisionWithoutAUnitIsAChangeAndNotAnInternalError(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	f.revise(func(p *store.InsertRevisionParams) { p.Unit = nil })
	f.wantOutdated(r)
}

func TestAcceptWaitsForAConcurrentRevisionAndThenRefuses(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	err := f.acceptDuringRevision(r, func(p *store.InsertRevisionParams) { p.Quantity = ptr(int32(9)) })
	wantConflict(t, err, quote.TargetPublication)
	f.noAcceptance()
}

func TestAcceptWaitsForAConcurrentBudgetRevisionAndThenAccepts(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	must(t, f.acceptDuringRevision(r, func(p *store.InsertRevisionParams) { p.BudgetPerUnit, p.Currency = ptr(int64(90)), ptr("TWD") }))
}

func TestALiveAcceptanceIsReportedBeforeTheChangedRequest(t *testing.T) {
	f := newFixture(t)
	first := f.respond(f.publication, idfixture.Store(11), version{goods: 400})
	other := f.respond(f.publication, idfixture.Store(12), version{goods: 500})
	a, err := f.service().Accept(t.Context(), f.acceptIn(first, 1))
	must(t, err)
	f.revise(func(p *store.InsertRevisionParams) { p.Quantity = ptr(int32(9)) })
	_, err = f.service().Accept(t.Context(), f.acceptIn(other, 1))
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Reason != apperr.ReasonRfqCheckoutAlreadyActive || ae.Metadata["orderNo"] != a.OrderNo {
		t.Fatalf("err = %v", err)
	}
	if got := f.acceptability(other); got != model.AcceptabilityIneligible {
		t.Fatalf("買家列表 = %s", got)
	}
}

func (f *fixture) acceptDuringRevision(r ids.SellerResponseID, edit func(*store.InsertRevisionParams)) error {
	t := f.t
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	held, release := make(chan struct{}), make(chan struct{})
	revised := make(chan error, 1)
	go func() {
		revised <- f.d.InTx(ctx, func(ctx context.Context) error {
			q := store.New(f.d.Conn(ctx))
			owner := f.buyer
			if _, err := q.SupersedeActiveRevision(ctx, store.SupersedeActiveRevisionParams{RequestID: f.request, BuyerID: &owner}); err != nil {
				return err
			}
			p := store.InsertRevisionParams{
				ID: ids.New[ids.RequestRevisionID](uuid.NewV7), RevisionNo: f.revisionNo + 1, ParentRevisionID: &f.revision, Item: ptr("帆布袋"), Quantity: ptr(int32(3)), Unit: ptr("PIECE"),
				RegionCode: ptr("TW"), AdministrativeArea: ptr("63000"), Locality: ptr("63000020"), Now: start, RequestID: f.request, BuyerID: &owner,
			}
			edit(&p)
			if _, err := q.InsertRevision(ctx, p); err != nil {
				return err
			}
			close(held)
			<-release
			return nil
		})
	}()
	select {
	case <-held:
	case err := <-revised:
		t.Fatalf("改版交易沒有走到持鎖：%v", err)
	}

	in := f.acceptIn(r, 1)
	accepted := make(chan error, 1)
	go func() {
		_, err := f.service().Accept(ctx, in)
		accepted <- err
	}()
	for f.count(`pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE '%FOR UPDATE OF v%'`) == 0 {
		select {
		case err := <-accepted:
			close(release)
			t.Fatalf("接受沒有等版本列的鎖就結束了：%v", err)
		case <-ctx.Done():
			close(release)
			t.Fatal("逾時：接受沒有卡在版本列的鎖上")
		case <-time.After(5 * time.Millisecond):
		}
	}
	close(release)
	must(t, <-revised)
	return <-accepted
}
