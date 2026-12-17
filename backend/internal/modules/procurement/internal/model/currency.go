package model

import "github.com/Will413028/hawkr/backend/internal/platform/money"

const DeliveryRegion = "TW"

func BuyerCurrency() string {
	currency, _ := money.CurrencyForRegion(DeliveryRegion)
	return currency
}
