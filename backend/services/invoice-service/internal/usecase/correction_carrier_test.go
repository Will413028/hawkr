package usecase

import (
	"testing"
	"time"

	"github.com/Will413028/hawkr/go-pkg/codemeta"

	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

func TestBuildReissueDocument_CarrierSurvivesReissue(t *testing.T) {
	now := time.Date(2026, 9, 5, 3, 0, 0, 0, time.UTC)
	carrier := "3J0002"
	orig := domain.Document{
		ID:              111,
		IssuerID:        222,
		DocumentKind:    codemeta.InvoiceDocumentKindB2c.Value,
		FulfillmentMode: codemeta.InvoiceFulfillmentModeAmegoAuto.Value,
		SnapshotVersion: 1,
		TaxRateBps:      domain.TaxRateBps,
		CarrierType:     &carrier,
	}
	const carrierValue = "/GHI+.2"
	revised := domain.ReviseDocumentSnapshot{
		RecipientType:  codemeta.InvoiceRecipientTypeBuyer.Value,
		RecipientName:  "買家",
		RecipientTaxID: domain.B2CBuyerIdentifier,
		CarrierType:    &carrier,
		CarrierID1:     carrierValue,
		CarrierID2:     carrierValue,
	}
	lines := []domain.NewDocumentLine{{
		LineSeq: 1, LineType: codemeta.InvoiceLineTypeProduct.Value,
		Description: "商品", Quantity: 1, UnitPrice: 100, NetAmount: 100,
		TaxCategory: int16(domain.TaxCategoryTaxable),
	}}

	got := buildReissueDocument(999, orig, revised, lines, "O123456789", 2, now)

	if got.CarrierType != carrier {
		t.Errorf("CarrierType = %q, want %q", got.CarrierType, carrier)
	}
	if got.CarrierID1 == "" {
		t.Error("🔴 重開票的載具顯碼是空的 —— 買家的載具在作廢重開之後消失了")
	}
	if got.CarrierID1 != got.CarrierID2 {
		t.Errorf("顯碼 %q ≠ 隱碼 %q —— AMEGO 會回 3040131，重開票開不出來",
			got.CarrierID1, got.CarrierID2)
	}
}

func TestRevisedCarrierFromIdentity(t *testing.T) {
	const b2c = "B2C"
	b2b := codemeta.InvoiceDocumentKindB2b.Value

	t.Run("手機條碼：折成 AMEGO 原生詞彙並帶值", func(t *testing.T) {
		id := checkoutIdentity{
			CarrierType:  codemeta.InvoiceCarrierTypeMobileBarcode.Value,
			CarrierValue: "/GHI+.2",
			HasCarrier:   true,
		}
		ct, cv, dc := revisedCarrierFromIdentity(b2c, id)
		if ct == nil || *ct != domain.AmegoCarrierMobileBarcode {
			t.Fatalf("carrierType = %v, want %q（CodeMeta Value 必須折成原生詞彙）",
				ct, domain.AmegoCarrierMobileBarcode)
		}
		if cv != "/GHI+.2" {
			t.Errorf("🔴 carrierValue = %q —— 空的話重開票會被 AMEGO 回 3040132", cv)
		}
		if dc != nil {
			t.Errorf("有載具時捐贈碼必須為 nil（chk_invdoc_exclusive），實得 %v", *dc)
		}
	})

	t.Run("自然人憑證", func(t *testing.T) {
		id := checkoutIdentity{
			CarrierType:  codemeta.InvoiceCarrierTypeCitizenCert.Value,
			CarrierValue: "AB12345678901234",
			HasCarrier:   true,
		}
		ct, cv, _ := revisedCarrierFromIdentity(b2c, id)
		if ct == nil || *ct != domain.AmegoCarrierCitizenCert {
			t.Fatalf("carrierType = %v, want %q", ct, domain.AmegoCarrierCitizenCert)
		}
		if cv == "" {
			t.Error("carrierValue 是空的")
		}
	})

	t.Run("B2B：四欄全清", func(t *testing.T) {
		id := checkoutIdentity{
			CarrierType:  codemeta.InvoiceCarrierTypeMobileBarcode.Value,
			CarrierValue: "/GHI+.2",
			HasCarrier:   true,
			BuyerTaxID:   "22223223",
		}
		ct, cv, dc := revisedCarrierFromIdentity(b2b, id)
		if ct != nil || cv != "" || dc != nil {
			t.Errorf("B2B 應四欄全清，實得 (%v,%q,%v)", ct, cv, dc)
		}
	})

	t.Run("捐贈：載具空、捐贈碼有值", func(t *testing.T) {
		id := checkoutIdentity{
			CarrierType:  codemeta.InvoiceCarrierTypeDonation.Value,
			DonationCode: "25885",
		}
		ct, cv, dc := revisedCarrierFromIdentity(b2c, id)
		if ct != nil {
			t.Errorf("捐贈時 carrierType 必須為 nil，實得 %q", *ct)
		}
		if cv != "" {
			t.Errorf("捐贈時 carrierValue 必須為空，實得 %q", cv)
		}
		if dc == nil || *dc != "25885" {
			t.Errorf("捐贈碼 = %v, want 25885", dc)
		}
	})
}

func TestRevisedCarrierFromIdentity_TypeAndValueGoTogether(t *testing.T) {
	id := checkoutIdentity{
		CarrierType:  codemeta.InvoiceCarrierTypeMobileBarcode.Value,
		CarrierValue: "",
		HasCarrier:   true,
		PreferenceID: 7501935856077242368,
	}
	ct, cv, _ := revisedCarrierFromIdentity("B2C", id)
	if ct != nil || cv != "" {
		t.Errorf("🔴 載具值為空時填了類型 (%v,%q) —— chk_invdoc_carrier_pair 是雙向等式，"+
			"DB 會 23514，帶載具的發票完全不能更正", ct, cv)
	}
}
