package model

import "uuid"

type TaxIDStore struct {
	TaxID       string
	StoreID     uuid.UUID
	StoreName   *string
	CompanyName *string
	KYCStatus   KYCStatus
}
