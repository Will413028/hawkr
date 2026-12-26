//go:build integration

package seller_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/testkit/jobsfixture"
)

const kindPaymentEnsure = "payment.account_ensure"

var (
	enabledSnapshot     = payment.Snapshot{Transfers: payment.CapabilityActive, PayoutsActive: true}
	needsSellerSnapshot = payment.Snapshot{Transfers: payment.CapabilityRestricted, Details: []payment.StatusDetail{{Resolution: payment.ResolutionSellerAction, Reason: "routine_onboarding"}}}
	rejectedSnapshot    = payment.Snapshot{Transfers: payment.CapabilityRejected, Details: []payment.StatusDetail{{Resolution: payment.ResolutionPlatformAction, Reason: "rejected.fraud"}}}
)

func (f *fixture) queuedStoreIDs(t *testing.T, kind string) []int64 {
	t.Helper()
	queued, err := jobsfixture.Args(context.Background(), f.db, kind)
	must(t, err)
	var out []int64
	for _, raw := range queued {
		var v struct {
			StoreID int64 `json:"store_id"`
		}
		must(t, json.Unmarshal(raw, &v))
		out = append(out, v.StoreID)
	}
	return out
}

func listingMissing(s Store) []Requirement {
	for _, st := range CapabilitiesOf(s) {
		if st.Capability == CapPublicListing {
			return st.Missing
		}
	}
	return nil
}

func (f *fixture) paymentAccount(t *testing.T, storeID int64) payment.Account {
	t.Helper()
	a, err := f.payments.Account(context.Background(), storeID)
	must(t, err)
	return a
}

func (f *fixture) ensureAccount(t *testing.T, storeID int64) string {
	t.Helper()
	must(t, f.payments.EnsureAccount(context.Background(), storeID, false))
	a := f.paymentAccount(t, storeID)
	if a.ExternalAccountID == nil {
		t.Fatalf("建立之後仍沒有外部帳戶：%+v", a)
	}
	return *a.ExternalAccountID
}

func (f *fixture) setPayment(t *testing.T, storeID int64, s payment.Snapshot) {
	t.Helper()
	external := ""
	if a := f.paymentAccount(t, storeID); a.ExternalAccountID != nil {
		external = *a.ExternalAccountID
	} else {
		external = f.ensureAccount(t, storeID)
	}
	f.payment.Set(external, s)
	again, err := f.payments.SyncAccount(context.Background(), storeID)
	must(t, err)
	if again {
		t.Fatalf("沒有事件卻要求再跑一輪")
	}
}

func (f *fixture) setContactEmails(t *testing.T, accountID int64, verified, selfEntered *string) {
	t.Helper()
	ctx := context.Background()
	_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE identity.accounts SET email = $2, self_entered_email = $3 WHERE id = $1", accountID, verified, selfEntered)
	must(t, err)
}

func TestCreateReadsTheAccountContactEmailAtCreationTimeVerifiedFirst(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	accountID, s := f.open(t)
	f.setContactEmails(t, accountID, ptr("Pay.Out@Example.COM"), ptr("self@example.com"))
	d := f.savedDraft(t, kycDraft(accountID))
	sub, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: d.Version})
	must(t, err)
	must(t, approve(f, sub))
	f.setContactEmails(t, accountID, ptr("Changed@example.com"), nil)
	f.ensureAccount(t, s.StoreID)
	if got := f.payment.ConfigureEmails(); !slices.Equal(got, []string{"changed@example.com"}) {
		t.Fatalf("provider 收到的信箱=%v，預期建立當下已驗證的 email（小寫）", got)
	}
}

func TestApprovalWithoutAContactEmailQueuesCreationAndCreationFailsWithoutCallingTheProvider(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	accountID, s := f.open(t)
	f.setContactEmails(t, accountID, nil, ptr("seller@example.com"))
	d := f.savedDraft(t, kycDraft(accountID))
	sub, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: d.Version})
	must(t, err)
	f.setContactEmails(t, accountID, nil, nil)
	must(t, approve(f, sub))
	if got := f.queuedStoreIDs(t, kindPaymentEnsure); !slices.Equal(got, []int64{s.StoreID}) {
		t.Fatalf("核准排入的建立 job=%v", got)
	}
	must(t, f.payments.EnsureAccount(ctx, s.StoreID, false))
	if ensures, _, _ := f.payment.Calls(); ensures != 0 {
		t.Fatalf("沒有信箱仍呼叫了 provider：%d 次", ensures)
	}
	if a := f.paymentAccount(t, s.StoreID); a.ExternalAccountID != nil || a.CreateFailedAt == nil {
		t.Fatalf("帳戶=%+v，預期沒有外部帳戶且記下建立失敗", a)
	}
}

func TestCreateUsesTheSelfEnteredEmailWhenThereIsNoVerifiedOne(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	accountID, s := f.open(t)
	f.setContactEmails(t, accountID, nil, ptr("self@example.com"))
	d := f.savedDraft(t, kycDraft(accountID))
	sub, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: d.Version})
	must(t, err)
	must(t, approve(f, sub))
	f.ensureAccount(t, s.StoreID)
	if got := f.payment.ConfigureEmails(); !slices.Equal(got, []string{"self@example.com"}) {
		t.Fatalf("provider 收到的信箱=%v", got)
	}
}

func (f *fixture) reapprove(t *testing.T, accountID int64, email string) {
	t.Helper()
	ctx := context.Background()
	_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.kyc_applications SET status = 'CANCELLED', decided_at = NULL WHERE store_id IN (SELECT store_id FROM seller.stores WHERE account_id = $1)", accountID)
	must(t, err)
	f.setContactEmails(t, accountID, &email, nil)
	d := f.savedDraft(t, kycDraft(accountID))
	sub, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: d.Version})
	must(t, err)
	must(t, approve(f, sub))
}

func TestSubmitKYCRequiresAContactEmail(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	accountID, _ := f.open(t)
	f.setContactEmails(t, accountID, nil, nil)
	d := f.savedDraft(t, kycDraft(accountID))
	_, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: d.Version})
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindFailedPrecondition || ae.Reason != apperr.ReasonContactEmailRequired {
		t.Fatalf("err=%v，預期 FailedPrecondition 與 CONTACT_EMAIL_REQUIRED", err)
	}
	if got := f.count(t, "SELECT count(*) FROM seller.kyc_applications WHERE status = 'DRAFT'"); got != 1 {
		t.Fatalf("申請應仍是草稿，草稿數=%d", got)
	}
	f.setContactEmails(t, accountID, nil, ptr("seller@example.com"))
	_, err = f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: d.Version})
	must(t, err)
}

func TestReapprovalQueuesCreationAgainAndCreationUsesTheCurrentContactEmail(t *testing.T) {
	t.Parallel()
	f := setup(t)
	accountID, s := f.approvedWith(t)
	must(t, jobsfixture.Complete(context.Background(), f.db, kindPaymentEnsure))
	f.reapprove(t, accountID, "New.Owner@Example.com")
	if got := f.queuedStoreIDs(t, kindPaymentEnsure); !slices.Equal(got, []int64{s.StoreID, s.StoreID}) {
		t.Fatalf("兩次核准排入的建立 job=%v", got)
	}
	f.ensureAccount(t, s.StoreID)
	if got := f.payment.ConfigureEmails(); !slices.Equal(got, []string{"new.owner@example.com"}) {
		t.Fatalf("provider 收到的信箱=%v，預期建立當下帳號的信箱", got)
	}
}

func TestApprovalQueuesOneAccountCreationThroughPayment(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, s := f.approvedStore(t)
	if got := f.queuedStoreIDs(t, kindPaymentEnsure); !slices.Equal(got, []int64{s.StoreID}) {
		t.Fatalf("核准排入的建立 job=%v", got)
	}
	if ensures, _, _ := f.payment.Calls(); ensures != 0 {
		t.Fatalf("核准呼叫了 provider：%d 次", ensures)
	}
	a := f.paymentAccount(t, s.StoreID)
	if a.Status != payment.StatusNotCreated || a.ExternalAccountID != nil || a.Provider != payment.FakeName || a.TransfersActive {
		t.Fatalf("建立中的列=%+v", a)
	}
	if v := f.payment.Violations(); len(v) != 0 {
		t.Fatalf("違反呼叫規則：%v", v)
	}
}

func (f *fixture) recordTransactions(t *testing.T, table string) {
	t.Helper()
	for _, sql := range []string{
		`CREATE TABLE public.tx_log (source text NOT NULL, xid xid8 NOT NULL)`,
		`CREATE FUNCTION public.record_tx() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	INSERT INTO public.tx_log VALUES (CASE WHEN TG_TABLE_NAME = 'river_job' THEN to_jsonb(NEW)->>'kind' ELSE 'write' END, pg_current_xact_id());
	RETURN NEW;
END $$`,
		`CREATE TRIGGER record_tx AFTER INSERT ON ` + jobs.Schema + `.river_job FOR EACH ROW EXECUTE FUNCTION public.record_tx()`,
		`CREATE TRIGGER record_tx AFTER UPDATE ON ` + table + ` FOR EACH ROW EXECUTE FUNCTION public.record_tx()`,
	} {
		_, err := f.db.Pool().Exec(context.Background(), sql)
		must(t, err)
	}
}

func (f *fixture) wantQueuedWithTheWrite(t *testing.T, kind string) {
	t.Helper()
	queued := f.count(t, "SELECT count(*) FROM public.tx_log WHERE source = $1", kind)
	together := f.count(t, "SELECT count(*) FROM public.tx_log q WHERE q.source = $1 AND EXISTS (SELECT FROM public.tx_log w WHERE w.source = 'write' AND w.xid = q.xid)", kind)
	if queued != 1 || together != 1 {
		t.Fatalf("%s 排入 %d 次，其中 %d 次和 seller 的寫入在同一個交易，預期各 1", kind, queued, together)
	}
}

func TestApprovalQueuesTheAccountCreationInItsOwnTransaction(t *testing.T) {
	t.Parallel()
	f := setup(t)
	accountID, _ := f.open(t)
	d := f.savedDraft(t, kycDraft(accountID))
	sub, err := f.module.SubmitKYC(context.Background(), SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: d.Version})
	must(t, err)
	f.recordTransactions(t, "seller.kyc_applications")
	must(t, approve(f, sub))
	f.wantQueuedWithTheWrite(t, kindPaymentEnsure)
}

func TestExposureRequiresTheTransfersCapabilityOfThePaymentAccount(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	accountID, s := f.approvedStore(t)
	f.logoed(t, accountID, s)
	for _, snap := range []payment.Snapshot{
		{},
		{Transfers: payment.CapabilityPending},
		needsSellerSnapshot,
		rejectedSnapshot,
	} {
		f.setPayment(t, s.StoreID, snap)
		if got := f.exposed(t, s.StoreID); len(got) != 0 {
			t.Fatalf("快照 %+v 下店家可曝光", snap)
		}
		cur, err := f.module.Store(ctx, s.StoreID)
		must(t, err)
		if missing := listingMissing(cur); !slices.Equal(missing, []Requirement{RequirementOnboardingComplete}) {
			t.Fatalf("快照 %+v 的缺項=%v", snap, missing)
		}
	}
	f.setPayment(t, s.StoreID, enabledSnapshot)
	if got := f.exposed(t, s.StoreID); !slices.Equal(got, []int64{s.StoreID}) {
		t.Fatalf("轉帳能力啟用後 exposed=%v", got)
	}
	if a := f.paymentAccount(t, s.StoreID); a.Status != payment.StatusEnabled || !a.TransfersActive || !a.PayoutsActive {
		t.Fatalf("帳戶=%+v", a)
	}
	if n := f.count(t, "SELECT count(*) FROM seller.payout_capabilities WHERE store_id = $1 AND transfers_active AND provider = 'fake'", s.StoreID); n != 1 {
		t.Fatalf("閘門副本沒有跟著轉帳能力啟用：%d", n)
	}
	f.setPayment(t, s.StoreID, needsSellerSnapshot)
	if got := f.exposed(t, s.StoreID); len(got) != 0 {
		t.Fatalf("轉帳能力又失效後仍可曝光：%v", got)
	}
	accountID2, s2, sub2 := f.submitted(t)
	_ = accountID2
	must(t, approve(f, sub2))
	if got := f.exposed(t, s2.StoreID); len(got) != 0 {
		t.Fatalf("還沒有同步過（沒有閘門副本）的店家可曝光：%v", got)
	}
}
