package model

import "github.com/Will413028/hawkr/backend/internal/platform/money"

func BuyerCurrency() string {
	currency, _ := money.CurrencyForRegion(money.DefaultBuyerRegion)
	return currency
}
