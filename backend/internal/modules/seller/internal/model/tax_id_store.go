package model

type TaxIDStore struct {
	TaxID       string
	StoreID     int64
	StoreName   *string
	CompanyName *string
	KYCStatus   KYCStatus
}
