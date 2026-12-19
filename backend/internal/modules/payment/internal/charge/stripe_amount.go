package charge

import (
	"fmt"
	"math"

	"github.com/Will413028/hawkr/backend/internal/platform/money"
)

var stripeExponentExceptions = map[string]int{
	"ISK": 2,
	"UGX": 2,
}

type exponents struct {
	stripe  int
	booking int
}

var bookingCurrencies = money.BookingCodes

var settlementCurrencies = []string{"USD"}

var exponentsOf = func(currency string) (exponents, error) {
	booking, err := money.BookingExponent(currency)
	if err != nil {
		return exponents{}, err
	}
	iso, err := money.ISOExponent(currency)
	if err != nil {
		return exponents{}, err
	}
	return exponents{stripe: stripeExponent(currency, iso), booking: booking}, nil
}

func stripeExponent(currency string, iso int) int {
	if exception, ok := stripeExponentExceptions[currency]; ok {
		return exception
	}
	return iso
}

func checkExponents() error {
	for _, currency := range bookingCurrencies() {
		e, err := exponentsOf(currency)
		if err != nil {
			return fmt.Errorf("charge：幣別 %s 的小數位查不到：%w", currency, err)
		}
		if e.stripe < e.booking {
			return fmt.Errorf("charge：幣別 %s 的 Stripe 小數位 %d 小於平台記帳小數位 %d，送給 Stripe 的金額換算不是整數倍", currency, e.stripe, e.booking)
		}
	}
	for _, currency := range settlementCurrencies {
		e, err := exponentsOf(currency)
		if err != nil {
			return fmt.Errorf("charge：入帳幣別 %s 的小數位查不到：%w", currency, err)
		}
		if e.booking < e.stripe {
			return fmt.Errorf("charge：入帳幣別 %s 的平台記帳小數位 %d 小於 Stripe 小數位 %d，金流商回報的入帳金額換成記帳單位會有餘數", currency, e.booking, e.stripe)
		}
	}
	return nil
}

func pow10(n int) int64 {
	v := int64(1)
	for range n {
		v *= 10
	}
	return v
}

func toStripeMinor(currency string, amount int64) (int64, error) {
	e, err := exponentsOf(currency)
	if err != nil {
		return 0, fmt.Errorf("%w：Stripe adapter 不支援幣別 %q：%w", ErrPermanent, currency, err)
	}
	if e.stripe < e.booking {
		return 0, fmt.Errorf("%w：幣別 %q 的 Stripe 小數位小於平台記帳小數位", ErrPermanent, currency)
	}
	factor := pow10(e.stripe - e.booking)
	if amount > math.MaxInt64/factor || amount < math.MinInt64/factor {
		return 0, fmt.Errorf("%w：金額 %d 換成 Stripe 最小單位溢位", ErrPermanent, amount)
	}
	return amount * factor, nil
}

func fromStripeEcho(currency string, amount int64) (int64, error) {
	e, err := exponentsOf(currency)
	if err != nil {
		return 0, fmt.Errorf("charge：Stripe 回了不支援的幣別 %q：%w", currency, err)
	}
	if e.stripe < e.booking {
		return 0, fmt.Errorf("charge：幣別 %q 的 Stripe 小數位小於平台記帳小數位", currency)
	}
	factor := pow10(e.stripe - e.booking)
	if amount%factor != 0 {
		return 0, fmt.Errorf("charge：Stripe 回音的金額 %d %s 不是我們送出的記帳單位的整數倍", amount, currency)
	}
	return amount / factor, nil
}

func settlementMinor(currency string, amount int64) (int64, error) {
	e, err := exponentsOf(currency)
	if err != nil {
		return 0, fmt.Errorf("charge：入帳幣別 %q 不在幣別表：%w", currency, err)
	}
	return convertSettlement(amount, e)
}

func convertSettlement(amount int64, e exponents) (int64, error) {
	if e.stripe >= e.booking {
		factor := pow10(e.stripe - e.booking)
		if amount%factor != 0 {
			return 0, fmt.Errorf("charge：入帳金額 %d 的 Stripe 小數位 %d 與記帳小數位 %d 不整除，幣別表設定錯誤", amount, e.stripe, e.booking)
		}
		return amount / factor, nil
	}
	factor := pow10(e.booking - e.stripe)
	if amount > math.MaxInt64/factor || amount < math.MinInt64/factor {
		return 0, fmt.Errorf("charge：入帳金額 %d 換成記帳單位溢位", amount)
	}
	return amount * factor, nil
}
