package model

import (
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type TaxIDStore struct {
	TaxID       string
	StoreID     ids.StoreID
	StoreName   *string
	CompanyName *string
	KYCStatus   KYCStatus
}
