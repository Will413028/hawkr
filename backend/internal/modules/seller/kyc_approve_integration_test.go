//go:build integration

package seller_test

import (
	"context"
	"errors"
	"testing"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *fixture) approvedStore(t *testing.T) (int64, Store) {
	t.Helper()
	accountID, s, sub := f.submitted(t)
	must(t, approve(f, sub))
	return accountID, s
}

func (q *queue) count(kind string) int {
	n := 0
	for _, k := range q.kinds() {
		if k == kind {
			n++
		}
	}
	return n
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

func subscribeFail[E any](f *fixture, err error) {
	events.Subscribe(f.bus, func(context.Context, E) error { return err })
}

func TestStaleEtagAfterApproveAndRejectConflicts(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	approved, rejected := record[KYCApproved](f), record[KYCRejected](f)
	_, _, sub := f.submitted(t)
	first, err := f.module.ApproveKYC(ctx, ApproveKYCInput{ApplicationID: sub.ID, ExpectedVersion: sub.Version, AdminID: idfixture.Admin(9)})
	must(t, err)
	for _, v := range []int64{sub.Version, sub.Version - 1} {
		if _, err := f.module.ApproveKYC(ctx, ApproveKYCInput{ApplicationID: sub.ID, ExpectedVersion: v, AdminID: idfixture.Admin(9)}); apperr.KindOf(err) != apperr.KindVersionConflict {
			t.Fatalf("approve version %d: %v", v, err)
		}
	}
	if _, err := f.module.RejectKYC(ctx, RejectKYCInput{ApplicationID: sub.ID, ExpectedVersion: sub.Version, AdminID: idfixture.Admin(9), Issues: anIssue(), Reason: "資料不符"}); apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("reject after approve: %v", err)
	}
	if _, err := f.module.ApproveKYC(ctx, ApproveKYCInput{ApplicationID: sub.ID, ExpectedVersion: first.Version, AdminID: idfixture.Admin(9)}); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("approve at the current version: %v", err)
	}
	if n := f.count(t, "SELECT count(*) FROM seller.kyc_reviews WHERE action='APPROVE'"); n != 1 || len(approved.all()) != 1 {
		t.Fatalf("reviews=%d events=%d", n, len(approved.all()))
	}
	if n := f.count(t, "SELECT count(*) FROM seller.kyc_applications WHERE application_id=$1 AND version=$2 AND status='APPROVED'", sub.ID, first.Version); n != 1 {
		t.Fatalf("application changed after the stale requests")
	}

	_, _, sub2 := f.submitted(t)
	done, err := f.module.RejectKYC(ctx, RejectKYCInput{ApplicationID: sub2.ID, ExpectedVersion: sub2.Version, AdminID: idfixture.Admin(9), Issues: anIssue(), Reason: "資料不符"})
	must(t, err)
	if _, err := f.module.RejectKYC(ctx, RejectKYCInput{ApplicationID: sub2.ID, ExpectedVersion: sub2.Version, AdminID: idfixture.Admin(9), Issues: anIssue(), Reason: "資料不符"}); apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("reject retry: %v", err)
	}
	if _, err := f.module.ApproveKYC(ctx, ApproveKYCInput{ApplicationID: sub2.ID, ExpectedVersion: sub2.Version, AdminID: idfixture.Admin(9)}); apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("approve after reject: %v", err)
	}
	if n := f.count(t, "SELECT count(*) FROM seller.kyc_reviews WHERE action='REJECT'"); n != 1 || len(rejected.all()) != 1 || f.count(t, "SELECT count(*) FROM seller.kyc_applications WHERE application_id=$1 AND version=$2 AND status='REJECTED'", sub2.ID, done.Version) != 1 {
		t.Fatalf("reviews=%d events=%d", n, len(rejected.all()))
	}
}

func TestApproveIsAtomicWithTheAccountRequest(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, s, sub := f.submitted(t)
	boom := errors.New("boom")
	subscribeFail[KYCApproved](f, boom)
	if err := approve(f, sub); !errors.Is(err, boom) {
		t.Fatalf("err=%v", err)
	}
	if n := f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id=$1", s.StoreID); n != 0 {
		t.Fatalf("payment accounts=%d", n)
	}
	if n := f.count(t, "SELECT count(*) FROM seller.kyc_applications WHERE store_id=$1 AND status='SUBMITTED'", s.StoreID); n != 1 {
		t.Fatalf("application is no longer SUBMITTED")
	}
}

func TestApproveRequestsThePaymentAccountForTheStoreOwner(t *testing.T) {
	t.Parallel()
	f := setup(t)
	accountID, s := f.approvedStore(t)
	if accountID == s.StoreID {
		t.Fatalf("帳號與店家編號相同，分不出傳錯：%d", accountID)
	}
	if n := f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id=$1 AND owner_account_id=$2", s.StoreID, accountID); n != 1 {
		t.Fatalf("payment account of store %d does not belong to account %d", s.StoreID, accountID)
	}
}
