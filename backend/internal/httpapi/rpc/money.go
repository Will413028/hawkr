package rpc

import (
	"context"
	"errors"
	"fmt"

	moneypb "google.golang.org/genproto/googleapis/type/money"

	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/money"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func ParseMoney(ctx context.Context, path string, m *moneypb.Money) (string, int64, error) {
	currency, minor, err := money.FromProto(m)
	if err != nil {
		developer, sentence := moneyProblem(uitext.LocaleFrom(ctx), err)
		return "", 0, parseError(path, path+" "+developer, sentence)
	}
	return currency, minor, nil
}

func ParseOptionalMoney(ctx context.Context, path string, m *moneypb.Money) (string, *int64, error) {
	if m == nil {
		return "", nil, nil
	}
	currency, minor, err := ParseMoney(ctx, path, m)
	if err != nil {
		return "", nil, err
	}
	return currency, &minor, nil
}

func moneyProblem(l uitext.Locale, err error) (string, uitext.Message) {
	switch {
	case errors.Is(err, money.ErrNil):
		return "is required", text.CommonAmountRequired(l)
	case errors.Is(err, money.ErrUnsupportedCurrency):
		return "has an unsupported currency", text.CommonAmountCurrencyUnsupported(l)
	case errors.Is(err, money.ErrFractionTooFine):
		return "has more decimal places than the currency allows", text.CommonAmountTooPrecise(l)
	case errors.Is(err, money.ErrSignMismatch):
		return "has units and nanos of different signs", text.CommonAmountInvalid(l)
	default:
		return "is out of range", text.CommonAmountOutOfRange(l)
	}
}

type Amounts struct {
	currency string
	err      error
}

func NewAmounts(currency string) *Amounts { return &Amounts{currency: currency} }

func (a *Amounts) Of(minor int64) *moneypb.Money {
	m, err := money.ToProto(a.currency, minor)
	if err != nil && a.err == nil {
		a.err = fmt.Errorf("httpapi: money %q: %w", a.currency, err)
	}
	return m
}

func (a *Amounts) Opt(minor *int64) *moneypb.Money {
	if minor == nil {
		return nil
	}
	return a.Of(*minor)
}

func (a *Amounts) Err() error { return a.err }
