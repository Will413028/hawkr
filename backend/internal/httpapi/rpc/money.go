package rpc

import (
	"errors"
	"fmt"

	moneypb "google.golang.org/genproto/googleapis/type/money"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/money"
)

func ParseMoney(path string, m *moneypb.Money) (string, int64, error) {
	currency, minor, err := money.FromProto(m)
	if err != nil {
		return "", 0, MoneyFieldError(path, path+" "+moneyProblem(err))
	}
	return currency, minor, nil
}

func ParseOptionalMoney(path string, m *moneypb.Money) (string, *int64, error) {
	if m == nil {
		return "", nil, nil
	}
	currency, minor, err := ParseMoney(path, m)
	if err != nil {
		return "", nil, err
	}
	return currency, &minor, nil
}

func MoneyFieldError(path, message string) error {
	key := fieldIndex.ReplaceAllString(path, "[]")
	return WithFieldPaths(apperr.InvalidInputOn([]string{path}, "%s", message), FieldPaths{key: key})
}

func moneyProblem(err error) string {
	switch {
	case errors.Is(err, money.ErrNil):
		return "必填"
	case errors.Is(err, money.ErrUnsupportedCurrency):
		return "的幣別不在平台支援的範圍內"
	case errors.Is(err, money.ErrFractionTooFine):
		return "的小數位超過該幣別的最小單位"
	case errors.Is(err, money.ErrSignMismatch):
		return "的整數與小數部分正負號不一致"
	default:
		return "的金額超出範圍"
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
