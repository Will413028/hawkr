package domain

import (
	"fmt"
	"strconv"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
)

type TaxCategory int16

const (
	TaxCategoryTaxable  TaxCategory = 1
	TaxCategoryZeroRate TaxCategory = 2
	TaxCategoryExempt   TaxCategory = 3

	TaxCategoryMixed TaxCategory = 9
)

func (tc TaxCategory) IsLineLevel() bool {
	return tc == TaxCategoryTaxable || tc == TaxCategoryZeroRate || tc == TaxCategoryExempt
}

func (tc TaxCategory) IsHeaderLevel() bool {
	return tc.IsLineLevel() || tc == TaxCategoryMixed
}

func (tc TaxCategory) String() string { return strconv.Itoa(int(tc)) }

func TaxCategoryToDB(tc codemeta.InvoiceTaxCategory) (int16, error) {
	n, err := strconv.Atoi(tc.Value)
	if err != nil {
		return 0, fmt.Errorf("tax category value not numeric: %q", tc.Value)
	}
	return int16(n), nil
}

func TaxCategoryFromDB(v int16) (codemeta.InvoiceTaxCategory, bool) {
	return codemeta.InvoiceTaxCategoryFromValue(strconv.Itoa(int(v)))
}

func TaxCategoryToAmego(tc TaxCategory) (string, error) {
	meta, ok := TaxCategoryFromDB(int16(tc))
	if !ok {
		return "", fmt.Errorf("invoice: tax category has no CodeMeta entry: %d", int16(tc))
	}
	return meta.Value, nil
}

type TaxCategoryResolver interface {
	ResolveProduct(skuID string) TaxCategory
}

type SellerDefaultTaxResolver struct{ Default TaxCategory }

func (r SellerDefaultTaxResolver) ResolveProduct(string) TaxCategory { return r.Default }
