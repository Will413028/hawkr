package sellerside

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/quote"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

var base = time.Date(2026, 11, 24, 3, 4, 5, 123456789, time.UTC)

func validInput() model.QuoteInput {
	days := int32(5)
	return model.QuoteInput{
		ResponseType: model.ResponseTypeManualQuote, SpecNote: " 規格如圖 ",
		OfferedQuantity: 12, Currency: "TWD", GoodsAmount: 1000, ShippingAmount: 50,
		TotalAmount: 1050, HandlingDays: &days, ValidDays: 14,
	}
}

func fieldsOf(t *testing.T, err error) []string {
	t.Helper()
	if err == nil {
		t.Fatal("要回欄位違規，得到 nil")
	}
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("要是 INVALID_ARGUMENT，得到 %v", err)
	}
	var e *apperr.Error
	if !errors.As(err, &e) {
		t.Fatalf("要是 apperr.Error，得到 %v", err)
	}
	var fields []string
	for _, v := range e.FieldViolations() {
		fields = append(fields, v.Field)
	}
	return fields
}

func TestNormalizeQuoteCanonicalizesTextAndTheDate(t *testing.T) {
	in := validInput()
	promised := time.Date(2026, 12, 1, 23, 30, 0, 0, time.FixedZone("x", 8*3600))
	in.PromisedDeliveryDate = &promised
	n, err := normalizeQuote(uitext.ZhTW, in)
	if err != nil {
		t.Fatal(err)
	}
	if n.SpecNote != "規格如圖" || n.OfferedQuantity != 12 || n.Currency != "TWD" {
		t.Errorf("正規化結果 = %+v", n)
	}
	if want := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC); !n.PromisedDeliveryDate.Equal(want) {
		t.Errorf("預計到貨日是日曆日，不換時區：%v", n.PromisedDeliveryDate)
	}
}

func TestQuoteHashEqualsTheHashOfTheStoredValues(t *testing.T) {
	n, err := normalizeQuote(uitext.ZhTW, validInput())
	if err != nil {
		t.Fatal(err)
	}
	q := quoteOf(n, validUntil(base.Truncate(time.Microsecond), n.ValidDays))
	h1, err := quote.PayloadHash(q)
	if err != nil {
		t.Fatal(err)
	}
	stored := q
	stored.ValidUntil = time.UnixMicro(q.ValidUntil.UnixMicro())
	h2, err := quote.PayloadHash(stored)
	if err != nil {
		t.Fatal(err)
	}
	if h1 != h2 {
		t.Errorf("送出時算的 hash %s 與存成微秒再讀回算的 %s 不同", h1, h2)
	}
}

func TestValidUntilCountsDaysFromTheSubmissionInstant(t *testing.T) {
	from := time.Date(2026, 11, 23, 23, 30, 0, 0, time.FixedZone("x", -5*3600))
	if got, want := validUntil(from, 7), from.Add(7*24*time.Hour); !got.Equal(want) {
		t.Errorf("有效期 = %v，要 %v", got, want)
	}
}

func TestNormalizeQuoteRejects(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*model.QuoteInput)
		field  string
	}{
		{"沒有回價方式", func(q *model.QuoteInput) { q.ResponseType = "" }, "ResponseType"},
		{"未知回價方式", func(q *model.QuoteInput) { q.ResponseType = "OTHER" }, "ResponseType"},
		{"沒有數量", func(q *model.QuoteInput) { q.OfferedQuantity = 0 }, "OfferedQuantity"},
		{"數量負數", func(q *model.QuoteInput) { q.OfferedQuantity = -1 }, "OfferedQuantity"},
		{"數量超過上限", func(q *model.QuoteInput) { q.OfferedQuantity = model.MaxQuantity + 1 }, "OfferedQuantity"},
		{"總額不等於貨款加運費", func(q *model.QuoteInput) { q.TotalAmount = 1051 }, "TotalAmount"},
		{"金額負數", func(q *model.QuoteInput) { q.ShippingAmount = -1; q.TotalAmount = 999 }, "ShippingAmount"},
		{"金額相加溢位", func(q *model.QuoteInput) { q.GoodsAmount = 1<<63 - 1; q.ShippingAmount = 1 }, "TotalAmount"},
		{"沒有處理天數", func(q *model.QuoteInput) { q.HandlingDays = nil }, "HandlingDays"},
		{"處理天數 0", func(q *model.QuoteInput) { n := int32(0); q.HandlingDays = &n }, "HandlingDays"},
		{"處理天數 31", func(q *model.QuoteInput) { n := int32(31); q.HandlingDays = &n }, "HandlingDays"},
		{"沒有有效天數", func(q *model.QuoteInput) { q.ValidDays = 0 }, "ValidDays"},
		{"有效天數不在清單", func(q *model.QuoteInput) { q.ValidDays = 15 }, "ValidDays"},
		{"幣別不在支援範圍", func(q *model.QuoteInput) { q.Currency = "ZZZ" }, "Currency"},
		{"規格說明 1001 字", func(q *model.QuoteInput) { q.SpecNote = strings.Repeat("字", 1001) }, "SpecNote"},
		{"含 NUL", func(q *model.QuoteInput) { q.TermsNote = "a\x00b" }, "TermsNote"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := validInput()
			c.mutate(&in)
			_, err := normalizeQuote(uitext.ZhTW, in)
			if fields := fieldsOf(t, err); !slices.Equal(fields, []string{c.field}) {
				t.Errorf("違規欄位 = %v，要 %s", fields, c.field)
			}
		})
	}
}

func TestNormalizeQuoteAcceptsBoundaries(t *testing.T) {
	in := validInput()
	in.SpecNote = strings.Repeat("字", 1000)
	in.OfferedQuantity = model.MaxQuantity
	in.GoodsAmount, in.ShippingAmount, in.TotalAmount = 0, 0, 0
	if _, err := normalizeQuote(uitext.ZhTW, in); err != nil {
		t.Fatalf("邊界值要通過：%v", err)
	}
}

func TestHandlingDaysRange(t *testing.T) {
	for _, days := range []int32{model.MinHandlingDays, model.MaxHandlingDays} {
		in := validInput()
		in.HandlingDays = &days
		n, err := normalizeQuote(uitext.ZhTW, in)
		if err != nil || *n.HandlingDays != days {
			t.Errorf("處理天數 %d 要可送出：%+v、%v", days, n, err)
		}
	}
	if model.MinHandlingDays != 1 || model.MaxHandlingDays != 30 {
		t.Errorf("處理天數值域 = %d–%d，要 1–30", model.MinHandlingDays, model.MaxHandlingDays)
	}
}

func TestReasonCode(t *testing.T) {
	if r, err := reasonCode("   "); err != nil || r != nil {
		t.Errorf("空白是沒填：%v %v", r, err)
	}
	if r, err := reasonCode(" PRICE "); err != nil || r == nil || *r != "PRICE" {
		t.Errorf("要去頭尾空白：%v %v", r, err)
	}
	if _, err := reasonCode(strings.Repeat("a", 65)); err == nil {
		t.Error("65 字要被擋")
	}
	if _, err := reasonCode(strings.Repeat("a", 64)); err != nil {
		t.Errorf("64 字要通過：%v", err)
	}
}

func TestParseVersion(t *testing.T) {
	for raw, want := range map[string]int32{"": 0, "1": 1, "42": 42} {
		if got, err := ParseVersion("v", raw); err != nil || got != want {
			t.Errorf("%q = %d、%v", raw, got, err)
		}
	}
	for _, raw := range []string{"0", "-1", "x", "1.5", "99999999999"} {
		if _, err := ParseVersion("v", raw); err == nil {
			t.Errorf("%q 要被擋", raw)
		}
	}
}
