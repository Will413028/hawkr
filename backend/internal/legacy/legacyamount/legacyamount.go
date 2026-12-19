package legacyamount

import (
	"context"
	"log/slog"
	"strconv"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/money"
)

const maxDigits = 18

func Check(ctx context.Context, log *slog.Logger, currency string) error {
	exponent, err := money.BookingExponent(currency)
	if err == nil && exponent == 0 {
		return nil
	}
	log.ErrorContext(ctx, "legacy：訂單幣別的記帳小數位不是 0，舊介面的整數金額無法無損表示", "currency", currency, "booking_exponent", exponent, "err", err)
	return apperr.FailedPrecondition("訂單幣別的金額不是整數單位，舊介面不支援")
}

func Format(ctx context.Context, log *slog.Logger, currency string, minor int64) (string, error) {
	if err := Check(ctx, log, currency); err != nil {
		return "", err
	}
	return strconv.FormatInt(minor, 10), nil
}

func Parse(ctx context.Context, log *slog.Logger, currency, raw string) (amount int64, problem string, err error) {
	if err := Check(ctx, log, currency); err != nil {
		return 0, "", err
	}
	amount, problem = positive(raw)
	return amount, problem, nil
}

func positive(raw string) (amount int64, problem string) {
	if len(raw) == 0 || len(raw) > maxDigits {
		return 0, "金額不合法"
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v <= 0 {
		return 0, "金額必須是正整數"
	}
	return v, ""
}
