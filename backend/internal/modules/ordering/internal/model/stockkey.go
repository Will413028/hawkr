package model

import (
	"fmt"
	"uuid"
)

func StockDeductionKey(checkoutID, storeID uuid.UUID) string {
	return fmt.Sprintf("checkout:%s:store:%s", checkoutID, storeID)
}
