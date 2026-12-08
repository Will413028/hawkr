package domain

import "github.com/Will413028/hawkr/go-pkg/codemeta"

const (
	AmegoCarrierMobileBarcode = "3J0002"
	AmegoCarrierCitizenCert   = "CQ0001"
	AmegoCarrierNone          = ""
)

func CarrierTypeToAmego(ct codemeta.InvoiceCarrierType) (string, bool) {
	switch ct.Code {
	case codemeta.InvoiceCarrierTypeMobileBarcode.Code:
		return AmegoCarrierMobileBarcode, true
	case codemeta.InvoiceCarrierTypeCitizenCert.Code:
		return AmegoCarrierCitizenCert, true
	case codemeta.InvoiceCarrierTypeTaxId.Code, codemeta.InvoiceCarrierTypeDonation.Code:
		return AmegoCarrierNone, true
	default:
		return "", false
	}
}

func CarrierTypeFromAmego(s string) (codemeta.InvoiceCarrierType, bool) {
	switch s {
	case AmegoCarrierMobileBarcode:
		return codemeta.InvoiceCarrierTypeMobileBarcode, true
	case AmegoCarrierCitizenCert:
		return codemeta.InvoiceCarrierTypeCitizenCert, true
	default:
		return codemeta.InvoiceCarrierType{}, false
	}
}

func CarrierUsesAmegoCarrierField(ct codemeta.InvoiceCarrierType) bool {
	v, ok := CarrierTypeToAmego(ct)
	return ok && v != AmegoCarrierNone
}
