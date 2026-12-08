//go:build integration

package postgres

import (
	"context"
	"strings"
	"testing"
	"time"
)

func timeNowPlus2Days() time.Time { return time.Now().Add(48 * time.Hour) }

func TestReceiptTaxMustBeZero(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	issuerID := seedIssuerFor(ctx, t, pool, nextID()%1_000_000_000)

	insert := func(kind string, sales, tax, total int64, receiptNo, taxID *string) error {
		id := nextID()
		_, err := pool.Exec(ctx,
			`INSERT INTO invoice_documents (
			   id, issuer_id, issuer_name_snapshot, source_type, source_ref, trigger_type,
			   recipient_type, recipient_ref_id, recipient_name, recipient_tax_id,
			   document_kind, fulfillment_mode, status,
			   snapshot_version, issue_attempt_seq,
			   sales_amount, tax_amount, total_amount, tax_type, tax_rate_bps,
			   receipt_no, issue_not_before, statutory_deadline_at)
			 VALUES ($1, $2, 'seed-issuer', 'ORDER', $3, 'AUTO',
			         'BUYER', 2623900520, '消費者', $4,
			         $5, $6, 'PENDING',
			         1, 1,
			         $7, $8, $9, 1, 500,
			         $10, now() - interval '1 day', $11)`,
			id, issuerID, "O"+itoa(id%1_000_000_000), taxID,
			kind, modeOf(kind),
			sales, tax, total, receiptNo, deadlineFor(kind))
		return err
	}

	receiptNo := "R" + itoa(nextID()%1_000_000_000)
	zeros := "0000000000"
	b2bTaxID := "12345678"

	t.Run("RECEIPT 稅額 0 ⇒ 通過", func(t *testing.T) {
		if err := insert("RECEIPT", 100, 0, 100, &receiptNo, &zeros); err != nil {
			t.Fatalf("正常的收據被擋下來了：%v —— 這條 CHECK 誤傷了正常路徑", err)
		}
	})

	t.Run("RECEIPT 稅額非 0 ⇒ 23514", func(t *testing.T) {
		no2 := "R" + itoa(nextID()%1_000_000_000)
		err := insert("RECEIPT", 95, 5, 100, &no2, &zeros)
		if err == nil {
			t.Fatal("收據寫進了一個營業稅額而 DB 放行 —— " +
				"收據是免用統一發票的憑證，那個數字會直接印進 PDF，屬對外不實記載")
		}
		if !strings.Contains(err.Error(), "chk_invdoc_receipt_tax") {
			t.Fatalf("擋下來的是別條約束：%v —— 本測試要驗的是 chk_invdoc_receipt_tax", err)
		}
	})

	t.Run("B2B 稅額非 0 ⇒ 通過（沒有誤傷拆稅）", func(t *testing.T) {
		if err := insert("B2B", 95, 5, 100, nil, &b2bTaxID); err != nil {
			t.Fatalf("B2B 的拆稅被擋下來了：%v —— 這條 CHECK 只該管 RECEIPT", err)
		}
	})
}

func deadlineFor(kind string) any {
	if kind == "RECEIPT" {
		return nil
	}
	return timeNowPlus2Days()
}

func modeOf(kind string) string {
	if kind == "RECEIPT" {
		return "PLATFORM_RECEIPT"
	}
	return "AMEGO_AUTO"
}
