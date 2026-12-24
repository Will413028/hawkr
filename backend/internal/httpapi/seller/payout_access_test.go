package seller

import (
	"context"
	"errors"
	"slices"
	"testing"

	"connectrpc.com/connect"

	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
)

type windingDown struct {
	denied error
	latest model.Store
	owed   bool
}

func (w windingDown) ActingStore(context.Context, int64, model.Capability) (model.Store, error) {
	return model.Store{}, w.denied
}

func (w windingDown) LatestStore(context.Context, int64) (model.Store, error) { return w.latest, nil }

func (w windingDown) HasUnsettledPayouts(context.Context, int64) (bool, error) { return w.owed, nil }

func TestAClosingOrClosedStoreWithUnsettledPayoutsKeepsOnlyTheStoreViewOnboardingAndEarnings(t *testing.T) {
	t.Parallel()
	denied := errors.New("denied")
	var payoutProcedures []string
	for procedure, d := range declarations {
		if d.payout {
			payoutProcedures = append(payoutProcedures, procedure)
		}
	}
	slices.Sort(payoutProcedures)
	want := []string{
		"/hawkr.seller.v1alpha1.SellerAppService/CreatePaymentOnboardingSession",
		"/hawkr.seller.v1alpha1.SellerAppService/GetMyOnboarding",
		"/hawkr.seller.v1alpha1.SellerAppService/GetMyOrderEarnings",
		"/hawkr.seller.v1alpha1.SellerAppService/GetMyPaymentAccount",
		"/hawkr.seller.v1alpha1.SellerAppService/GetMyStore",
		"/hawkr.seller.v1alpha1.SellerAppService/RefreshMyPaymentAccount",
	}
	if !slices.Equal(payoutProcedures, want) {
		t.Fatalf("放行的方法 = %v", payoutProcedures)
	}
	for name, tc := range map[string]struct {
		status model.Status
		owed   bool
		allow  bool
	}{
		"關閉中且有未撥款項": {model.Closing, true, true},
		"已關閉且有未撥款項": {model.Closed, true, true},
		"已關閉但款項已了結": {model.Closed, false, false},
		"營業中被擋":     {model.Active, true, false},
	} {
		fake := windingDown{denied: denied, latest: model.Store{StoreID: 11, Status: tc.status}, owed: tc.owed}
		i, err := NewInterceptor(fake, fake, &limiterFake{})
		if err != nil {
			t.Fatal(err)
		}
		for procedure := range declarations {
			if declarations[procedure].exemptReason != "" {
				continue
			}
			var storeID int64
			_, err := i.WrapUnary(func(ctx context.Context, _ connect.AnyRequest) (connect.AnyResponse, error) {
				s, err := storeFrom(ctx)
				storeID = s.StoreID
				return nil, err
			})(accountContext(7), fakeRequest{procedure: procedure})
			allowed := tc.allow && slices.Contains(want, procedure)
			if allowed && (err != nil || storeID != 11) {
				t.Errorf("%s %s：err=%v store=%d", name, procedure, err, storeID)
			}
			if !allowed && !errors.Is(err, denied) {
				t.Errorf("%s %s：應維持原本的拒絕，err=%v", name, procedure, err)
			}
		}
	}
}
