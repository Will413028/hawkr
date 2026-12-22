package sellerside

import (
	"encoding/json"
	"fmt"
	"math"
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

func instant(field string, t time.Time) (time.Time, error) {
	if t.IsZero() || t.Year() < 1 || t.Year() > 9999 {
		return time.Time{}, invalid(field, "%s 不是合法的時間", field)
	}
	return t.UTC().Truncate(time.Microsecond), nil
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

func NormalizeDraft(in model.QuoteInput) (model.QuoteInput, []byte, error) {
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
			return model.QuoteInput{}, nil, err
		}
	}
	if out.ResponseType != "" && !validResponseType(out.ResponseType) {
		return model.QuoteInput{}, nil, invalid("ResponseType", "ResponseType 不是有效的回價方式")
	}
	if out.TaxInclusionBasis != "" && !validTaxBasis(out.TaxInclusionBasis) {
		return model.QuoteInput{}, nil, invalid("TaxInclusionBasis", "TaxInclusionBasis 不是有效的稅別")
	}
	if out.Currency != "" && !money.Accepted(out.Currency) {
		return model.QuoteInput{}, nil, invalid("Currency", "Currency 的幣別不在平台支援的範圍內")
	}
	if out.OfferedQuantity < 0 || out.OfferedQuantity > model.MaxQuantity {
		return model.QuoteInput{}, nil, invalid("OfferedQuantity", "OfferedQuantity 必須是 1 到 %d 的整數", model.MaxQuantity)
	}
	for _, a := range []struct {
		field string
		v     int64
	}{{"GoodsAmount", out.GoodsAmount}, {"ShippingAmount", out.ShippingAmount}, {"TaxAmount", out.TaxAmount}, {"TotalAmount", out.TotalAmount}} {
		if err := nonNegative(a.field, a.v); err != nil {
			return model.QuoteInput{}, nil, err
		}
	}
	if out.Currency == "" && (out.GoodsAmount != 0 || out.ShippingAmount != 0 || out.TaxAmount != 0 || out.TotalAmount != 0) {
		return model.QuoteInput{}, nil, invalid("Currency", "Currency 必須與金額一起提供")
	}
	if d := out.HandlingDays; d != nil && (*d < model.MinHandlingDays || *d > model.MaxHandlingDays) {
		return model.QuoteInput{}, nil, invalid("HandlingDays", "HandlingDays 必須在 %d 到 %d 之間", model.MinHandlingDays, model.MaxHandlingDays)
	}
	if out.PromisedDelivery != nil {
		t, err := instant("PromisedDelivery", *out.PromisedDelivery)
		if err != nil {
			return model.QuoteInput{}, nil, err
		}
		out.PromisedDelivery = &t
	}
	if out.ValidUntil != nil {
		t, err := instant("ValidUntil", *out.ValidUntil)
		if err != nil {
			return model.QuoteInput{}, nil, err
		}
		out.ValidUntil = &t
	}
	payload, err := json.Marshal(out)
	if err != nil {
		return model.QuoteInput{}, nil, fmt.Errorf("sellerside：草稿序列化：%w", err)
	}
	return out, payload, nil
}

func validResponseType(v string) bool {
	return v == model.ResponseTypeManualQuote || v == model.ResponseTypeAcceptNonTerm
}

func validTaxBasis(v string) bool { return v == model.TaxIncluded || v == model.TaxExcluded }

type normalized struct {
	Quote model.SellerQuote
}

func normalizeQuote(in model.QuoteInput) (normalized, error) {
	d, _, err := NormalizeDraft(in)
	if err != nil {
		return normalized{}, err
	}
	switch {
	case !validResponseType(d.ResponseType):
		return normalized{}, invalid("ResponseType", "ResponseType 必須是有效的回價方式")
	case !validTaxBasis(d.TaxInclusionBasis):
		return normalized{}, invalid("TaxInclusionBasis", "TaxInclusionBasis 必須是有效的稅別")
	case d.Currency == "":
		return normalized{}, invalid("Currency", "Currency 不能是空的")
	case d.OfferedQuantity == 0:
		return normalized{}, invalid("OfferedQuantity", "OfferedQuantity 必須是 1 到 %d 的整數", model.MaxQuantity)
	case d.HandlingDays == nil:
		return normalized{}, invalid("HandlingDays", "HandlingDays 不能是空的")
	case d.ValidUntil == nil:
		return normalized{}, invalid("ValidUntil", "ValidUntil 不能是空的")
	}
	sum, ok := add(d.GoodsAmount, d.ShippingAmount, d.TaxAmount)
	if !ok || sum != d.TotalAmount {
		return normalized{}, invalid("TotalAmount", "TotalAmount 必須等於 GoodsAmount + ShippingAmount + TaxAmount")
	}
	return normalized{
		Quote: model.SellerQuote{
			ResponseType: d.ResponseType, SpecNote: d.SpecNote,
			OfferedQuantity: d.OfferedQuantity, Currency: d.Currency, GoodsAmount: d.GoodsAmount, ShippingAmount: d.ShippingAmount, TaxAmount: d.TaxAmount,
			TaxInclusionBasis: d.TaxInclusionBasis, TotalAmount: d.TotalAmount, HandlingDays: *d.HandlingDays, PromisedDelivery: d.PromisedDelivery,
			ValidUntil: *d.ValidUntil, TermsNote: d.TermsNote, DeviationDisclosure: d.DeviationDisclosure,
		},
	}, nil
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
