//go:build integration

package sellerfixture

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/paymenttest"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/seal"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

const (
	TaxIDOne = "33330333"
	TaxIDTwo = "04595257"

	FingerprintShared = "fp_shared_bank_0001"
	FingerprintOther  = "fp_other_bank_0002"

	ClosureRowSQL = `SELECT string_agg(r.kind, ',' ORDER BY r.kind, r.source_id),
	(array_agg(r.source_id ORDER BY r.kind, r.source_id) FILTER (WHERE r.kind = 'TERMINATION'))[1]::text
	FROM seller.store_closures c LEFT JOIN seller.store_closure_reasons r USING (store_id, closed_at)
	WHERE c.store_id = $1`
)

var EnabledSnapshot = payment.Snapshot{Transfers: payment.CapabilityActive, PayoutsActive: true}

func KYCDraft(accountID ids.AccountID) seller.KYCDraftInput {
	sellerType, productType := seller.KYCIndividual, "蔬果"
	return seller.KYCDraftInput{AccountID: accountID, SellerType: &sellerType, ProductType: &productType}
}

func CompanyDraft(accountID ids.AccountID, taxID string) seller.KYCDraftInput {
	sellerType, companyName, productType := seller.KYCCompany, "範例小農有限公司", "蔬果"
	return seller.KYCDraftInput{AccountID: accountID, SellerType: &sellerType, CompanyName: &companyName, TaxID: &taxID, ProductType: &productType}
}

func SaveDraft(t testing.TB, m *seller.Module, in seller.KYCDraftInput) seller.KYCApplication {
	t.Helper()
	a, err := m.SaveKYCDraft(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func Submit(t testing.TB, m *seller.Module, draft seller.KYCDraftInput) seller.KYCApplication {
	t.Helper()
	d := SaveDraft(t, m, draft)
	a, err := m.SubmitKYC(context.Background(), seller.SubmitKYCInput{AcceptedAgreements: seller.CurrentKYCAcceptances(), AccountID: draft.AccountID, ExpectedVersion: d.Version})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func Approve(m *seller.Module, a seller.KYCApplication) error {
	_, err := m.ApproveKYC(context.Background(), seller.ApproveKYCInput{ApplicationID: a.ID, ExpectedVersion: a.Version, AdminID: idfixture.Admin(9)})
	return err
}

func AnIssue() []seller.KYCIssue {
	return []seller.KYCIssue{{Field: "product_type", Code: seller.IssueOther, Message: "請確認商品類型"}}
}

func Reject(m *seller.Module, a seller.KYCApplication, issues ...seller.KYCIssue) (seller.KYCAdminApplication, error) {
	return m.RejectKYC(context.Background(), seller.RejectKYCInput{ApplicationID: a.ID, ExpectedVersion: a.Version, AdminID: idfixture.Admin(9), Reason: "請補件", Issues: issues})
}

func SetPayment(t testing.TB, payments *payment.Module, fake *paymenttest.Fake, storeID ids.StoreID, s payment.Snapshot) {
	t.Helper()
	ctx := context.Background()
	account := func() payment.Account {
		a, err := payments.Account(ctx, storeID)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	a := account()
	if a.ExternalAccountID == nil {
		if err := payments.EnsureAccount(ctx, storeID, false); err != nil {
			t.Fatal(err)
		}
		if a = account(); a.ExternalAccountID == nil {
			t.Fatalf("建立之後仍沒有外部帳戶：%+v", a)
		}
	}
	fake.Set(*a.ExternalAccountID, s)
	again, err := payments.SyncAccount(ctx, storeID)
	if err != nil {
		t.Fatal(err)
	}
	if again {
		t.Fatalf("沒有事件卻要求再跑一輪")
	}
}

func Exposed(t testing.TB, m *seller.Module, idList ...ids.StoreID) []ids.StoreID {
	t.Helper()
	got, err := m.ExposableStores(context.Background(), idList)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]ids.StoreID, 0, len(got))
	for _, e := range got {
		out = append(out, e.StoreID)
	}
	return out
}

func countStores(t testing.TB, d *db.DB, query string, storeID ids.StoreID) int {
	t.Helper()
	var n int
	if err := d.Conn(context.Background()).QueryRow(context.Background(), query, storeID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func Purged(t testing.TB, d *db.DB, storeID ids.StoreID) bool {
	t.Helper()
	return countStores(t, d, "SELECT count(*) FROM seller.stores WHERE store_id=$1 AND pii_purged_at IS NOT NULL", storeID) == 1
}

func Retired(t testing.TB, d *db.DB, storeID ids.StoreID) bool {
	t.Helper()
	return countStores(t, d, "SELECT count(*) FROM seller.stores WHERE store_id=$1 AND retired_at IS NOT NULL", storeID) == 1
}

func Row(t testing.TB, d *db.DB, table, key string, id any) []byte {
	t.Helper()
	var raw []byte
	if err := d.Conn(context.Background()).QueryRow(context.Background(),
		fmt.Sprintf("SELECT to_jsonb(t) FROM seller.%s t WHERE %s = $1 ORDER BY 1 LIMIT 1", table, key), id).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	return raw
}

func RotatedMAC() (*seal.MAC, error) {
	b64 := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	return seal.ParseMAC("rot2:" + b64("rotated-kyc-hash-hmac-key-0000002") + "," + "test1:" + b64("test-kyc-hash-hmac-key-000000001"))
}

func FileData(t testing.TB, c seller.FileContent) []byte {
	t.Helper()
	defer func() { _ = c.Body.Close() }()
	data, err := io.ReadAll(c.Body)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func WantViolation(t testing.TB, name string, err error, constraint string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || !strings.HasPrefix(pgErr.ConstraintName, constraint) {
		t.Errorf("%s：應該被 %s 擋下，得到 %v", name, constraint, err)
	}
}

func WantKind(t testing.TB, err error, kind apperr.Kind) {
	t.Helper()
	if apperr.KindOf(err) != kind {
		t.Fatalf("err=%v, want kind %v", err, kind)
	}
}

func Day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }
