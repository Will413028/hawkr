//go:build integration

package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Will413028/hawkr/go-pkg/crypto"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/repository/postgres"
)

const (
	qitBuyerA = int64(2623900520)
	qitBuyerB = int64(2688637900)

	qitCarrierPlain = "/T7R3U+P"
	qitEmailPlain   = "buyer-qit@example.com"
)

type qitEnv struct {
	pool     *pgxpool.Pool
	query    *Query
	docs     *postgres.DocumentRepository
	issuerID int64
	storeID  int64
}

func qitSetup(t *testing.T) *qitEnv {
	t.Helper()
	ctx := context.Background()
	pool := itPool(t)
	ring := itKeyRing(t)

	seq := time.Now().UnixNano()
	issuerID := seq
	storeID := seq%1_000_000_000 + 1

	if _, err := pool.Exec(ctx,
		`INSERT INTO invoice_issuers (id, issuer_type, issuer_ref_id, display_name, status)
		 VALUES ($1,'SELLER',$2,'查詢整合測試賣場','active')`, issuerID, storeID); err != nil {
		t.Fatalf("seed issuer: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO seller_tax_profiles
		   (id, issuer_id, review_status, claimed_obligation, default_tax_category, legal_name, tax_id)
		 VALUES ($1,$2,'APPROVED_INVOICE_REQUIRED','REQUIRED',1,'查詢整合測試股份有限公司','12345678')`,
		issuerID+1, issuerID); err != nil {
		t.Fatalf("seed tax profile: %v", err)
	}

	docs := postgres.NewDocumentRepository(pool, ring)
	ops := postgres.NewOperationRepository(pool)
	audit := postgres.NewAuditRepository(pool)
	prefs := postgres.NewBuyerPreferenceRepository(pool, ring)
	complaints := postgres.NewComplaintRepository(pool)

	q := NewQuery(
		postgres.NewIssuerRepository(pool),
		postgres.NewSellerTaxProfileRepository(pool),
		postgres.NewProviderAccountRepository(pool, ring),
		prefs, docs, ops, complaints, audit,
		postgres.NewAdjustmentRepository(pool),
		postgres.NewCorrectionRequestRepository(pool),
		postgres.NewOverviewRepository(pool),
		postgres.NewBusinessDayRepository(pool),
		postgres.NewProviderCutoverRepository(pool),
		postgres.NewManualUnlockRepository(pool),
		postgres.NewCancelledOrderRepository(pool),
		IssuanceConfig{MaxAttempts: 13, BaseBackoff: 30 * time.Second, MaxBackoff: 30 * time.Minute},
		nil,
	)
	return &qitEnv{pool: pool, query: q, docs: docs, issuerID: issuerID, storeID: storeID}
}

func qitSeedDocument(t *testing.T, env *qitEnv, docID int64, buyerID int64, orderNo string) domain.Document {
	t.Helper()
	ctx := context.Background()
	deadline := time.Now().UTC().Add(48 * time.Hour)
	taipei := time.Now().UTC()
	doc, inserted, err := env.docs.Create(ctx, domain.NewDocument{
		ID: docID, IssuerID: env.issuerID, IssuerNameSnapshot: "查詢整合測試賣場",
		SourceType: "ORDER", SourceRef: orderNo, TriggerType: "AUTO",
		RecipientType: "BUYER", RecipientRefID: &buyerID,
		RecipientName:  "測試買家",
		RecipientTaxID: "0000000000",
		RecipientEmail: qitEmailPlain,
		CarrierID1:     qitCarrierPlain,
		CarrierType:    "3J0002",
		DocumentKind:   "B2C", FulfillmentMode: "AMEGO_AUTO", Status: "PENDING",
		SnapshotVersion: 1, IssueAttemptSeq: 1,
		SalesAmount: 100, TaxAmount: 0, TotalAmount: 100, TaxType: 1, TaxRateBps: 500,
		Provider: "AMEGO", ProviderRequestNo: fmt.Sprintf("R%d", docID),
		InvoiceDateTaipei: &taipei, TaxPeriodCode: "11507",
		IssueNotBefore:      time.Now().UTC(),
		StatutoryDeadlineAt: &deadline,
		SourceSnapshot:      json.RawMessage(`{"orderNo":"` + orderNo + `"}`),
		Now:                 time.Now().UTC(),
	})
	if err != nil || !inserted {
		t.Fatalf("seed document: err=%v inserted=%v", err, inserted)
	}
	return doc
}

func TestIntegration_Query_TierA_ComplaintOwnerIsInSQLPredicate(t *testing.T) {
	ctx := context.Background()
	env := qitSetup(t)
	doc := qitSeedDocument(t, env, env.issuerID+100, qitBuyerA, "O000000101")

	complaintID := env.issuerID + 200
	if _, err := env.pool.Exec(ctx,
		`INSERT INTO invoice_complaints
		   (id, document_id, issuer_id, order_no, complainant_buyer_id, reason_code, description, status, sla_due_at)
		 VALUES ($1,$2,$3,$4,$5,'NOT_RECEIVED','沒收到發票','OPEN', NOW() + interval '3 days')`,
		complaintID, doc.ID, env.issuerID, "O000000101", qitBuyerA); err != nil {
		t.Fatalf("seed complaint: %v", err)
	}

	if _, err := env.query.GetBuyerComplaint(ctx, qitBuyerA, "O000000101", complaintID); err != nil {
		t.Fatalf("擁有者應該讀得到自己的申訴：%v", err)
	}

	_, foreignErr := env.query.GetBuyerComplaint(ctx, qitBuyerB, "O000000101", complaintID)
	if foreignErr == nil {
		t.Fatal("🔴 越權讀取成功了 —— complainant_buyer_id 沒有進 SQL 的 WHERE（§8.1.4(b)）")
	}
	_, missingErr := env.query.GetBuyerComplaint(ctx, qitBuyerB, "O000000101", complaintID+9999)
	if missingErr == nil {
		t.Fatal("不存在的 complaint_id 應該回錯誤")
	}

	assertSameDomainError(t, foreignErr, missingErr,
		"越權與不存在必須回同一個碼與同一段訊息（§8.1.4(c)：由同一行程式碼產生）")
	if !isBizCode(foreignErr, bizcode.InvoiceComplaintNotFound) {
		t.Fatalf("預期業務碼 %d，實得 %v", bizcode.InvoiceComplaintNotFound, foreignErr)
	}
}

func TestIntegration_Query_TierA_BuyerProfilesOwnerIsInSQLPredicate(t *testing.T) {
	ctx := context.Background()
	env := qitSetup(t)

	cipher, err := crypto.New("integration-master-key")
	if err != nil {
		t.Fatalf("crypto.New: %v", err)
	}
	blob, err := cipher.EncryptToBase64(qitCarrierPlain)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	prefID := env.issuerID + 300
	if _, err := env.pool.Exec(ctx,
		`INSERT INTO buyer_invoice_preferences
		   (id, buyer_id, preference_kind, carrier_type, carrier_value_ciphertext,
		    carrier_value_hash, carrier_value_mask, is_default)
		 VALUES ($1,$2,'MOBILE_BARCODE','3J0002',$3,'deadbeef','/T••••+P',true)`,
		prefID, qitBuyerA, blob); err != nil {
		t.Fatalf("seed preference: %v", err)
	}

	mine, err := env.query.ListBuyerProfiles(ctx, qitBuyerA, 1, 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if mine.Total != 1 || len(mine.Records) != 1 {
		t.Fatalf("擁有者應該看到 1 筆，實得 total=%d len=%d", mine.Total, len(mine.Records))
	}

	if got := mine.Records[0].DisplayValue; got != "/T••••+P" {
		t.Fatalf("display_value 應為已落庫的遮罩值，實得 %q", got)
	}
	if strings.Contains(fmt.Sprintf("%+v", mine), qitCarrierPlain) {
		t.Fatalf("🔴 載具明碼出現在回應裡：%+v", mine)
	}

	other, err := env.query.ListBuyerProfiles(ctx, qitBuyerB, 1, 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if other.Total != 0 || len(other.Records) != 0 {
		t.Fatalf("🔴 另一位買家看到了 %d 筆 —— buyer_id 沒有進 SQL 的 WHERE", other.Total)
	}
}

func TestIntegration_Query_AdminDocumentDetail_RevealsPlaintextAndWritesAuditRow(t *testing.T) {
	ctx := context.Background()
	env := qitSetup(t)
	doc := qitSeedDocument(t, env, env.issuerID+400, qitBuyerA, "O000000401")

	var stored string
	if err := env.pool.QueryRow(ctx,
		`SELECT carrier_id1_ciphertext FROM invoice_documents WHERE id=$1`, doc.ID).Scan(&stored); err != nil {
		t.Fatalf("read ciphertext: %v", err)
	}
	if stored == qitCarrierPlain {
		t.Fatal("🔴 載具明碼直接落庫了（§5.1.5 要求密文儲存）")
	}

	const actorID = int64(90001)
	view, err := env.query.GetDocumentForAdmin(ctx, actorID, doc.ID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if view.RevealedCarrierID != qitCarrierPlain {
		t.Fatalf("ADM 端載具應為明碼（§8.1.3(c) 裁定 2），實得 %q", view.RevealedCarrierID)
	}
	if view.RevealedEmail != qitEmailPlain {
		t.Fatalf("ADM 端 email 應為明碼，實得 %q", view.RevealedEmail)
	}

	var n int
	if err := env.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM invoice_admin_audit_logs
		  WHERE action='INVOICE_PII_REVEAL' AND resource_type='INVOICE_DOCUMENT'
		    AND resource_id=$1 AND actor_account_id=$2`, doc.ID, actorID).Scan(&n); err != nil {
		t.Fatalf("count audit rows: %v", err)
	}
	if n != 1 {
		t.Fatalf("🔴 每次揭露必須留一列 INVOICE_PII_REVEAL，實得 %d 列", n)
	}

	if _, err := env.query.GetDocumentForAdmin(ctx, actorID, doc.ID); err != nil {
		t.Fatalf("second read: %v", err)
	}
	if err := env.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM invoice_admin_audit_logs
		  WHERE action='INVOICE_PII_REVEAL' AND resource_id=$1`, doc.ID).Scan(&n); err != nil {
		t.Fatalf("count audit rows: %v", err)
	}
	if n != 2 {
		t.Fatalf("🔴 第二次揭露必須再留一列（否則反覆讀取只被記錄一次），實得 %d 列", n)
	}
}

func TestIntegration_Query_SellerTaxProfile_ForeignStoreGetsSameNotFound(t *testing.T) {
	ctx := context.Background()
	env := qitSetup(t)

	if _, err := env.query.GetSellerTaxProfile(ctx, env.storeID); err != nil {
		t.Fatalf("擁有者應該讀得到自己的稅務資格：%v", err)
	}

	_, foreignErr := env.query.GetSellerTaxProfile(ctx, env.storeID+1)
	_, missingErr := env.query.GetSellerTaxProfile(ctx, env.storeID+999_999)
	if foreignErr == nil || missingErr == nil {
		t.Fatal("別的 store_id 應該一律讀不到")
	}
	assertSameDomainError(t, foreignErr, missingErr, "別的 store_id 與不存在的 store_id 必須完全相同")
	if !isBizCode(foreignErr, bizcode.SellerTaxProfileNotFound) {
		t.Fatalf("預期 %d（不是 provider 的 9330），實得 %v", bizcode.SellerTaxProfileNotFound, foreignErr)
	}
}

func assertSameDomainError(t *testing.T, a, b error, why string) {
	t.Helper()
	if a.Error() != b.Error() {
		t.Fatalf("%s\n  a = %v\n  b = %v", why, a, b)
	}
}

func TestIntegration_Query_SellerCapability_SelfIssueEffectiveAnchorsOnStatus(t *testing.T) {
	env := qitSetup(t)
	ctx := context.Background()

	setStatus := func(status string) {
		t.Helper()
		if _, err := env.pool.Exec(ctx,
			`UPDATE seller_tax_profiles
			    SET review_status = $2, submitted_at = now(), pending_valid_until = now() + interval '30 days',
			        attestation_version = $3, attested_at = now(), tax_id = NULL
			  WHERE issuer_id = $1`,
			env.issuerID, status, SelfIssueTermsVersion); err != nil {
			t.Fatalf("seed %s: %v", status, err)
		}
	}

	setStatus("SUBMITTED")
	cap1, err := env.query.GetSellerCapability(ctx, env.storeID)
	if err != nil {
		t.Fatalf("GetSellerCapability: %v", err)
	}
	if cap1.SelfIssueEffective {
		t.Fatal("SUBMITTED（已簽、尚未具結）不得回 selfIssueEffective=true —— " +
			"那會讓 S01 對賣家宣告一個後端不會執行的責任")
	}
	if cap1.IntakeLimit.Applicable {
		t.Fatal("SUBMITTED 不在待審接單窗口內，intakeLimit 不該適用（與上面同一組事實）")
	}

	setStatus("SELF_ISSUE_PENDING")
	cap2, err := env.query.GetSellerCapability(ctx, env.storeID)
	if err != nil {
		t.Fatalf("GetSellerCapability: %v", err)
	}
	if !cap2.SelfIssueEffective {
		t.Fatal("SELF_ISSUE_PENDING 就是「自行開票責任生效中」，必須回 true")
	}
	if !cap2.IntakeLimit.Applicable {
		t.Fatal("SELF_ISSUE_PENDING 在待審接單窗口內，intakeLimit 必須適用")
	}
}
