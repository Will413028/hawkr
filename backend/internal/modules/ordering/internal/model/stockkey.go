package model

import (
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func StockDeductionKey(checkoutID ids.CheckoutID, storeID ids.StoreID) string {
	return fmt.Sprintf("checkout:%s:store:%s", checkoutID, storeID)
}
