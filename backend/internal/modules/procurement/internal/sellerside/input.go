package sellerside

import (
	"math"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/money"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func invalid(field, message string) error {
	return apperr.DeveloperOnly(apperr.KindInvalidInput, message).On(field)
}

func refuse(field string, m uitext.Message) error {
	return apperr.ForUser(apperr.KindInvalidInput, m).On(field)
}

func clean(field, v string) (string, error) {
	v = trimtext.Trim(v)
	if !utf8.ValidString(v) {
		return "", invalid(field, field+" is not valid UTF-8")
	}
	return v, nil
}

func note(l uitext.Locale, field string, label uitext.Message, v string, max int) (string, error) {
	v, err := clean(field, v)
	switch {
	case err != nil:
		return "", err
	case containsNUL(v):
		return "", refuse(field, proctext.ErrorQuoteTextInvalidCharacters(l, proctext.ErrorQuoteTextInvalidCharactersArgs{Field: label.String()}))
	case utf8.RuneCountInString(v) > max:
		return "", refuse(field, proctext.ErrorQuoteTextTooLong(l, proctext.ErrorQuoteTextTooLongArgs{Field: label.String(), Max: max}))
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
	v, err := clean("reason_code", raw)
	switch {
	case err != nil:
		return nil, err
	case containsNUL(v):
		return nil, invalid("reason_code", "reason_code must not contain NUL")
	case utf8.RuneCountInString(v) > model.MaxReasonCodeRunes:
		return nil, invalid("reason_code", "reason_code is too long")
	case v == "":
		return nil, nil
	}
	return &v, nil
}

func nonNegative(l uitext.Locale, field string, label uitext.Message, v int64) error {
	if v < 0 {
		return refuse(field, proctext.ErrorQuoteAmountNegative(l, proctext.ErrorQuoteAmountNegativeArgs{Field: label.String()}))
	}
	return nil
}

func validResponseType(v string) bool {
	return v == model.ResponseTypeManualQuote || v == model.ResponseTypeAcceptNonTerm
}

func normalizeQuote(l uitext.Locale, in model.QuoteInput) (model.QuoteInput, error) {
	out := in
	var err error
	texts := []struct {
		field string
		label uitext.Message
		dst   *string
		max   int
	}{
		{"SpecNote", proctext.QuoteFieldSpecNote(l), &out.SpecNote, model.MaxSpecNoteRunes},
		{"TermsNote", proctext.QuoteFieldTermsNote(l), &out.TermsNote, model.MaxTermsNoteRunes},
		{"DeviationDisclosure", proctext.QuoteFieldDeviation(l), &out.DeviationDisclosure, model.MaxDeviationDisclosureRunes},
	}
	for _, t := range texts {
		if *t.dst, err = note(l, t.field, t.label, *t.dst, t.max); err != nil {
			return model.QuoteInput{}, err
		}
	}
	switch {
	case !validResponseType(out.ResponseType):
		return model.QuoteInput{}, invalid("ResponseType", "ResponseType is not a valid response type")
	case !money.Accepted(out.Currency):
		return model.QuoteInput{}, invalid("Currency", "Currency is not supported")
	case out.OfferedQuantity < 1 || out.OfferedQuantity > model.MaxQuantity:
		return model.QuoteInput{}, refuse("OfferedQuantity", proctext.ErrorOfferedQuantityRange(l, proctext.ErrorOfferedQuantityRangeArgs{Max: model.MaxQuantity}))
	case out.HandlingDays == nil:
		return model.QuoteInput{}, refuse("HandlingDays", proctext.ErrorHandlingDaysRequired(l))
	case *out.HandlingDays < model.MinHandlingDays || *out.HandlingDays > model.MaxHandlingDays:
		return model.QuoteInput{}, refuse("HandlingDays", proctext.ErrorHandlingDaysRange(l, proctext.ErrorHandlingDaysRangeArgs{Min: model.MinHandlingDays, Max: model.MaxHandlingDays}))
	case !slices.Contains(validDayChoices, out.ValidDays):
		return model.QuoteInput{}, refuse("ValidDays", proctext.ErrorValidDaysInvalid(l))
	}
	for _, a := range []struct {
		field string
		label uitext.Message
		v     int64
	}{
		{"GoodsAmount", proctext.QuoteFieldGoodsAmount(l), out.GoodsAmount},
		{"ShippingAmount", proctext.QuoteFieldShippingAmount(l), out.ShippingAmount},
		{"TotalAmount", proctext.QuoteFieldTotalAmount(l), out.TotalAmount},
	} {
		if err := nonNegative(l, a.field, a.label, a.v); err != nil {
			return model.QuoteInput{}, err
		}
	}
	if d := out.PromisedDeliveryDate; d != nil {
		if d.Year() < 1 || d.Year() > 9999 {
			return model.QuoteInput{}, refuse("PromisedDeliveryDate", proctext.ErrorPromisedDateInvalid(l))
		}
		day := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
		out.PromisedDeliveryDate = &day
	}
	sum, ok := add(out.GoodsAmount, out.ShippingAmount)
	if !ok || sum != out.TotalAmount {
		return model.QuoteInput{}, invalid("TotalAmount", "TotalAmount must equal GoodsAmount + ShippingAmount")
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
