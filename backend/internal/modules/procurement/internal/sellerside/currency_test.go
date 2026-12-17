package sellerside

import (
	"context"
	"errors"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type currencyStores struct{ currency string }

func (currencyStores) LockNotRetired(context.Context, int64) error { return nil }
func (currencyStores) Store(context.Context, int64) (seller.Store, error) {
	return seller.Store{}, nil
}
func (c currencyStores) StoreCurrency(context.Context, int64) (string, error) { return c.currency, nil }

func wantInvalidField(t *testing.T, err error, field string) {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindInvalidInput {
		t.Fatalf("要 INVALID_ARGUMENT（%s），得到 %v", field, err)
	}
	for _, v := range ae.FieldViolations() {
		if v.Field == field {
			return
		}
	}
	t.Fatalf("INVALID_ARGUMENT 要指向 %s，得到 %v", field, ae.FieldViolations())
}

func TestQuoteCurrencyMustEqualTheStoreCurrency(t *testing.T) {
	svc := Service{Stores: currencyStores{currency: "JPY"}}
	wantInvalidField(t, svc.checkQuoteCurrency(t.Context(), 1, "TWD"), "Currency")
	if err := svc.checkQuoteCurrency(t.Context(), 1, "JPY"); err != nil {
		t.Fatalf("與店家幣別相同要通過：%v", err)
	}
	wantInvalidField(t, Service{Stores: currencyStores{currency: "TWD"}}.checkQuoteCurrency(t.Context(), 1, ""), "Currency")
}

func TestQuoteCurrencyMustEqualTheRangeCurrency(t *testing.T) {
	payload := model.SellerFacing{Currency: "TWD"}
	if err := checkRangeCurrency(context.Background(), "TWD", payload); err != nil {
		t.Fatalf("同幣別要通過：%v", err)
	}
	var ae *apperr.Error
	if err := checkRangeCurrency(context.Background(), "JPY", payload); !errors.As(err, &ae) || ae.Kind() != apperr.KindFailedPrecondition {
		t.Fatalf("幣別不同要 FAILED_PRECONDITION，不換算：%v", err)
	}
	for _, l := range []uitext.Locale{uitext.ZhTW, uitext.EN} {
		err := checkRangeCurrency(uitext.WithLocale(context.Background(), l), "JPY", payload)
		if !errors.As(err, &ae) || ae.Message != proctext.ErrorRangeCurrencyMismatch(l).Text || ae.Message == "" {
			t.Fatalf("%s 要用模組文字目錄的句子：%v", l, err)
		}
	}
	if err := checkRangeCurrency(context.Background(), "", payload); err == nil {
		t.Fatal("空幣別不是有效值")
	}
}

func TestNormalizeCurrency(t *testing.T) {
	_, _, err := NormalizeDraft(model.QuoteInput{GoodsAmount: 5})
	wantInvalidField(t, err, "Currency")
	_, _, err = NormalizeDraft(model.QuoteInput{Currency: "USD"})
	wantInvalidField(t, err, "Currency")
	if _, _, err := NormalizeDraft(model.QuoteInput{SpecNote: "只有文字"}); err != nil {
		t.Fatalf("沒有金額的草稿不需要幣別：%v", err)
	}
	q := validInput()
	q.Currency = ""
	_, err = normalizeQuote(q)
	wantInvalidField(t, err, "Currency")
	free := validInput()
	free.Currency, free.GoodsAmount, free.ShippingAmount, free.TaxAmount, free.TotalAmount = "", 0, 0, 0, 0
	_, err = normalizeQuote(free)
	wantInvalidField(t, err, "Currency")
	got, err := normalizeQuote(validInput())
	if err != nil || got.Quote.Currency != "TWD" {
		t.Fatalf("報價的幣別 = %q（%v）", got.Quote.Currency, err)
	}
}
