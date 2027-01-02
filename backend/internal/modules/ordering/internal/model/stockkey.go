package model

import (
	"fmt"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func StockDeductionKey(checkoutID uuid.UUID, storeID ids.StoreID) string {
	return fmt.Sprintf("checkout:%s:store:%s", checkoutID, storeID)
}
