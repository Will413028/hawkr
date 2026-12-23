package sellerside

import (
	"math"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/money"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
)

func invalid(field, format string, args ...any) error {
	return apperr.InvalidInputOn([]string{field}, format, args...)
}

func text(field, v string, max int) (string, error) {
	v = trimtext.Trim(v)
	switch {
	case !utf8.ValidString(v):
		return "", invalid(field, "%s 不是有效的 UTF-8", field)
	case containsNUL(v):
		return "", invalid(field, "%s 不得含 NUL 字元", field)
	case utf8.RuneCountInString(v) > max:
		return "", invalid(field, "%s 不得超過 %d 個字", field, max)
	}
	return v, nil
}

func containsNUL(v string) bool {
	for _, r := range v {
		if r == 0 {
			return true
		}
	}
	return false
}

func reasonCode(raw string) (*string, error) {
	v, err := text("reason_code", raw, model.MaxReasonCodeRunes)
	if err != nil || v == "" {
		return nil, err
	}
	return &v, nil
}

func nonNegative(field string, v int64) error {
	if v < 0 {
		return invalid(field, "%s 不可為負數", field)
	}
	return nil
}

func validResponseType(v string) bool {
	return v == model.ResponseTypeManualQuote || v == model.ResponseTypeAcceptNonTerm
}

func normalizeQuote(in model.QuoteInput) (model.QuoteInput, error) {
	out := in
	var err error
	texts := []struct {
		field string
		dst   *string
		max   int
	}{
		{"SpecNote", &out.SpecNote, model.MaxSpecNoteRunes},
		{"TermsNote", &out.TermsNote, model.MaxTermsNoteRunes},
		{"DeviationDisclosure", &out.DeviationDisclosure, model.MaxDeviationDisclosureRunes},
	}
	for _, t := range texts {
		if *t.dst, err = text(t.field, *t.dst, t.max); err != nil {
			return model.QuoteInput{}, err
		}
	}
	switch {
	case !validResponseType(out.ResponseType):
		return model.QuoteInput{}, invalid("ResponseType", "ResponseType 必須是有效的回價方式")
	case out.Currency == "":
		return model.QuoteInput{}, invalid("Currency", "Currency 不能是空的")
	case !money.Accepted(out.Currency):
		return model.QuoteInput{}, invalid("Currency", "Currency 的幣別不在平台支援的範圍內")
	case out.OfferedQuantity < 1 || out.OfferedQuantity > model.MaxQuantity:
		return model.QuoteInput{}, invalid("OfferedQuantity", "OfferedQuantity 必須是 1 到 %d 的整數", model.MaxQuantity)
	case out.HandlingDays == nil:
		return model.QuoteInput{}, invalid("HandlingDays", "HandlingDays 不能是空的")
	case *out.HandlingDays < model.MinHandlingDays || *out.HandlingDays > model.MaxHandlingDays:
		return model.QuoteInput{}, invalid("HandlingDays", "HandlingDays 必須在 %d 到 %d 之間", model.MinHandlingDays, model.MaxHandlingDays)
	case !slices.Contains(validDayChoices, out.ValidDays):
		return model.QuoteInput{}, invalid("ValidDays", "ValidDays 必須是 7、14、30、60 或 90")
	}
	for _, a := range []struct {
		field string
		v     int64
	}{{"GoodsAmount", out.GoodsAmount}, {"ShippingAmount", out.ShippingAmount}, {"TotalAmount", out.TotalAmount}} {
		if err := nonNegative(a.field, a.v); err != nil {
			return model.QuoteInput{}, err
		}
	}
	if d := out.PromisedDeliveryDate; d != nil {
		if d.Year() < 1 || d.Year() > 9999 {
			return model.QuoteInput{}, invalid("PromisedDeliveryDate", "PromisedDeliveryDate 不是合法的日期")
		}
		day := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
		out.PromisedDeliveryDate = &day
	}
	sum, ok := add(out.GoodsAmount, out.ShippingAmount)
	if !ok || sum != out.TotalAmount {
		return model.QuoteInput{}, invalid("TotalAmount", "TotalAmount 必須等於 GoodsAmount + ShippingAmount")
	}
	return out, nil
}

func quoteOf(in model.QuoteInput, until time.Time) model.SellerQuote {
	return model.SellerQuote{
		ResponseType: in.ResponseType, SpecNote: in.SpecNote, OfferedQuantity: in.OfferedQuantity, Currency: in.Currency,
		GoodsAmount: in.GoodsAmount, ShippingAmount: in.ShippingAmount, TotalAmount: in.TotalAmount, HandlingDays: *in.HandlingDays,
		PromisedDeliveryDate: in.PromisedDeliveryDate, ValidUntil: until, TermsNote: in.TermsNote, DeviationDisclosure: in.DeviationDisclosure,
	}
}

func add(vs ...int64) (int64, bool) {
	var sum int64
	for _, v := range vs {
		if v > math.MaxInt64-sum {
			return 0, false
		}
		sum += v
	}
	return sum, true
}
