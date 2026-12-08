package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

func TestGetComplaintForAdmin_CarriesStoreID(t *testing.T) {
	const (
		issuerPK int64 = 700001
		storeID  int64 = 2636840881
		cID      int64 = 7500965941417607168
	)
	now := time.Date(2026, 9, 3, 0, 0, 0, 0, time.UTC)
	q := (&Query{
		issuers:     &fakeIssuerRepo{issuer: domain.Issuer{ID: issuerPK, IssuerRefID: storeID}},
		complaints:  &fakeComplaintRepo{stored: domain.Complaint{ID: cID, IssuerID: issuerPK, SlaDueAt: now}},
		audit:       &fakeAudit{},
		businessDay: &fakeBizDays{},
		documents:   &fakeDocRepo{},
	}).WithClock(func() time.Time { return now })

	v, err := q.GetComplaintForAdmin(context.Background(), 2613330734, cID)
	if err != nil {
		t.Fatalf("GetComplaintForAdmin: %v", err)
	}
	if v.StoreID != storeID {
		t.Fatalf("StoreID = %d，want %d（issuer_ref_id）—— A08 的「賣家：」讀這一欄", v.StoreID, storeID)
	}
	if v.StoreID == issuerPK {
		t.Fatal("取到 IssuerID（PK）了 —— §6 明訂 store_id 與 issuer PK 不可互換")
	}
}

func TestComplaintView_BuyerAndSellerPathsLeaveStoreIDZero(t *testing.T) {
	now := time.Date(2026, 9, 3, 0, 0, 0, 0, time.UTC)
	q := (&Query{
		issuers:     &fakeIssuerRepo{issuer: domain.Issuer{ID: 700001, IssuerRefID: 2636840881}},
		complaints:  &fakeComplaintRepo{stored: domain.Complaint{ID: 1, IssuerID: 700001, SlaDueAt: now}},
		audit:       &fakeAudit{},
		businessDay: &fakeBizDays{},
		documents:   &fakeDocRepo{},
	}).WithClock(func() time.Time { return now })

	v, err := q.complaintView(context.Background(), domain.Complaint{ID: 1, IssuerID: 700001, SlaDueAt: now})
	if err != nil {
		t.Fatalf("complaintView: %v", err)
	}
	if v.StoreID != 0 {
		t.Fatalf("共用的 complaintView 不該自己填 StoreID（實得 %d）：那會讓買家面與賣家面"+
			"每次都多打一次 issuer 查詢，而它們的畫面根本不顯示它", v.StoreID)
	}
}
