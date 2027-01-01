package admin

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/campaign"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/voucher"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var errStop = errors.New("stop before the database")

type fakeBuyers struct {
	missing map[ids.BuyerID]bool
	stop    bool
	calls   [][]ids.BuyerID
}

func (f *fakeBuyers) Existing(_ context.Context, buyerIDs []ids.BuyerID) ([]ids.BuyerID, error) {
	f.calls = append(f.calls, slices.Clone(buyerIDs))
	var out []ids.BuyerID
	for _, id := range buyerIDs {
		if !f.missing[id] {
			out = append(out, id)
		}
	}
	if f.stop {
		return nil, errStop
	}
	return out, nil
}

func newService(b *fakeBuyers) *Service {
	return New(Deps{Campaign: campaign.New(campaign.Deps{}), Voucher: voucher.New(voucher.Deps{}), Buyers: b})
}

func fields(t *testing.T, err error) []string {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("不是 apperr：%v", err)
	}
	var out []string
	for _, v := range ae.FieldViolations() {
		out = append(out, v.Field)
	}
	return out
}

func numberedBuyers(n int) []ids.BuyerID {
	out := make([]ids.BuyerID, n)
	for i := range out {
		out[i] = idfixture.Buyer(int64(i + 1))
	}
	return out
}

var actor = adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test"}

func TestIssueBoundsTheRawListAndDeduplicatesBeforeTheBatchLimit(t *testing.T) {
	b := &fakeBuyers{stop: true}
	s := newService(b)

	_, err := s.Issue(context.Background(), actor, voucher.IssueInput{BuyerIDs: slices.Repeat([]ids.BuyerID{idfixture.Buyer(1)}, model.MaxIssueRequestBuyers+1)})
	if apperr.KindOf(err) != apperr.KindInvalidInput || len(b.calls) != 0 {
		t.Fatalf("原始長度超過上限：err=%v 查詢=%d 次", err, len(b.calls))
	}

	_, err = s.Issue(context.Background(), actor, voucher.IssueInput{BuyerIDs: numberedBuyers(model.MaxIssueBatch + 1)})
	if apperr.KindOf(err) != apperr.KindInvalidInput || len(b.calls) != 0 {
		t.Fatalf("501 個不重複：err=%v 查詢=%d 次", err, len(b.calls))
	}

	raw := append(numberedBuyers(model.MaxIssueBatch), idfixture.Buyer(1), idfixture.Buyer(2), idfixture.Buyer(3))
	if _, err = s.Issue(context.Background(), actor, voucher.IssueInput{BuyerIDs: raw}); !errors.Is(err, errStop) {
		t.Fatalf("500 個不重複加重複：err=%v，預期通過上限檢查走到買家查詢", err)
	}
	if len(b.calls) != 1 || len(b.calls[0]) != model.MaxIssueBatch {
		t.Fatalf("買家查詢收到的人數不是去重後的 %d 位：%v", model.MaxIssueBatch, len(b.calls))
	}
}

func TestIssueRejectsAnUnknownBuyerAtTheFirstRequestIndex(t *testing.T) {
	b := &fakeBuyers{missing: map[ids.BuyerID]bool{idfixture.Buyer(12): true, idfixture.Buyer(13): true}}
	s := newService(b)
	_, err := s.Issue(context.Background(), actor, voucher.IssueInput{BuyerIDs: []ids.BuyerID{idfixture.Buyer(9), idfixture.Buyer(9), idfixture.Buyer(13), idfixture.Buyer(12)}})
	if apperr.KindOf(err) != apperr.KindInvalidInput || !slices.Equal(fields(t, err), []string{"BuyerIDs[2]"}) {
		t.Fatalf("err=%v 欄位=%v，預期 invalid_input 指出 BuyerIDs[2]", err, fields(t, err))
	}
}

func TestCreateCampaignChecksTheTargetListBeforeWriting(t *testing.T) {
	b := &fakeBuyers{missing: map[ids.BuyerID]bool{idfixture.Buyer(12): true}}
	s := newService(b)
	spec := model.CampaignSpec{Title: "t"}

	_, err := s.CreateCampaign(context.Background(), actor, campaign.CreateInput{CampaignSpec: spec, TargetType: model.TargetDesignated, TargetBuyers: []ids.BuyerID{idfixture.Buyer(9), idfixture.Buyer(10), idfixture.Buyer(12)}})
	if !slices.Equal(fields(t, err), []string{"TargetBuyers[2]"}) {
		t.Fatalf("名單：err=%v 欄位=%v", err, fields(t, err))
	}
}
