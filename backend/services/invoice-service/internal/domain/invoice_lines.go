package domain

import (
	"errors"
	"fmt"
	"sort"
	"unicode/utf8"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
)

var (
	lineTypeProduct  = codemeta.InvoiceLineTypeProduct.Value
	lineTypeShipping = codemeta.InvoiceLineTypeShipping.Value
	lineTypeDiscount = codemeta.InvoiceLineTypeDiscount.Value
)

const DescriptionMaxRunes = 256

const (
	ShippingDescription = "運費"
	DiscountDescription = "優惠折抵"
)

var ErrZeroAmount = errors.New("invoice: order total actual amount is zero")

type DiscountFunding int

const (
	DiscountFundingUnknown  DiscountFunding = 0
	DiscountFundingSeller   DiscountFunding = 1
	DiscountFundingPlatform DiscountFunding = 2
)

type OrderItem struct {
	OrderItemID int64
	SkuID       string
	ProductName string
	SkuName     string
	Quantity    int32
	UnitPrice   int64
}

type OrderSnapshot struct {
	TotalOriginalAmount int64
	ShippingFee         int64
	DiscountAmount      int64
	TotalActualAmount   int64
	DiscountFunding     DiscountFunding
	Items               []OrderItem
}

type Line struct {
	LineSeq     int32
	LineType    string
	OrderItemID int64
	SkuID       string
	Description string
	Quantity    int32
	UnitPrice   int64
	NetAmount   int64
	TaxCategory TaxCategory

	AllocatedDiscount int64
	AllowanceableBase int64

	AllowancedAmount int64
}

func (l Line) Emitted() bool { return l.NetAmount != 0 }

func EmittedLines(lines []Line) []Line {
	out := make([]Line, 0, len(lines))
	for _, l := range lines {
		if l.Emitted() {
			out = append(out, l)
		}
	}
	return out
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	i := 0
	for idx := range s {
		if i == n {
			return s[:idx]
		}
		i++
	}
	return s
}

func productDescription(it OrderItem) string {
	name := it.ProductName
	if it.SkuName != "" && it.SkuName != it.ProductName {
		name = it.ProductName + " " + it.SkuName
	}
	return truncateRunes(name, DescriptionMaxRunes)
}

func BuildLines(snap OrderSnapshot, resolver TaxCategoryResolver) ([]Line, error) {
	if resolver == nil {
		return nil, fmt.Errorf("invoice: BuildLines requires a TaxCategoryResolver")
	}
	if snap.TotalActualAmount == 0 {
		return nil, ErrZeroAmount
	}
	if snap.TotalActualAmount < 0 || snap.ShippingFee < 0 || snap.DiscountAmount < 0 {
		return nil, fmt.Errorf("invoice: negative order amounts in snapshot")
	}

	items := make([]OrderItem, len(snap.Items))
	copy(items, snap.Items)
	sort.SliceStable(items, func(a, b int) bool { return items[a].OrderItemID < items[b].OrderItemID })

	lines := make([]Line, 0, len(items)+2)
	var productSubtotal int64
	for _, it := range items {
		cat := resolver.ResolveProduct(it.SkuID)
		gross := int64(it.Quantity) * it.UnitPrice
		productSubtotal += gross
		lines = append(lines, Line{
			LineSeq:     int32(len(lines) + 1),
			LineType:    lineTypeProduct,
			OrderItemID: it.OrderItemID,
			SkuID:       it.SkuID,
			Description: productDescription(it),
			Quantity:    it.Quantity,
			UnitPrice:   it.UnitPrice,
			NetAmount:   gross,
			TaxCategory: cat,
		})
	}
	productCount := len(lines)

	productDiscount := snap.DiscountAmount
	if productDiscount > productSubtotal {
		productDiscount = productSubtotal
	}
	shippingDiscount := snap.DiscountAmount - productDiscount

	if snap.ShippingFee > 0 {
		lines = append(lines, Line{
			LineSeq:           int32(len(lines) + 1),
			LineType:          lineTypeShipping,
			Description:       ShippingDescription,
			Quantity:          1,
			UnitPrice:         snap.ShippingFee,
			NetAmount:         snap.ShippingFee,
			TaxCategory:       TaxCategoryTaxable,
			AllocatedDiscount: shippingDiscount,
			AllowanceableBase: snap.ShippingFee - shippingDiscount,
		})
	}

	bucketCats, bucketGross := bucketsOf(lines[:productCount])
	bucketAlloc, err := AllocateLargestRemainder(bucketGross, productDiscount)
	if err != nil {
		return nil, fmt.Errorf("invoice: bucket allocation: %w", err)
	}

	discountByCategory := make(map[TaxCategory]int64, len(bucketCats)+1)
	for bi, cat := range bucketCats {
		discountByCategory[cat] += bucketAlloc[bi]

		idx := make([]int, 0, productCount)
		w := make([]int64, 0, productCount)
		for i := 0; i < productCount; i++ {
			if lines[i].TaxCategory == cat && lines[i].NetAmount > 0 {
				idx = append(idx, i)
				w = append(w, lines[i].NetAmount)
			}
		}
		lineAlloc, err := AllocateLargestRemainder(w, bucketAlloc[bi])
		if err != nil {
			return nil, fmt.Errorf("invoice: line allocation (tax category %d): %w", int16(cat), err)
		}
		for k, i := range idx {
			lines[i].AllocatedDiscount = lineAlloc[k]
			lines[i].AllowanceableBase = lines[i].NetAmount - lineAlloc[k]
		}
	}
	if shippingDiscount > 0 {
		discountByCategory[TaxCategoryTaxable] += shippingDiscount
	}

	cats := make([]TaxCategory, 0, len(discountByCategory))
	for c, v := range discountByCategory {
		if v > 0 {
			cats = append(cats, c)
		}
	}
	sort.Slice(cats, func(a, b int) bool { return cats[a] < cats[b] })
	for _, c := range cats {
		amount := discountByCategory[c]
		lines = append(lines, Line{
			LineSeq:           int32(len(lines) + 1),
			LineType:          lineTypeDiscount,
			Description:       DiscountDescription,
			Quantity:          1,
			UnitPrice:         -amount,
			NetAmount:         -amount,
			TaxCategory:       c,
			AllocatedDiscount: 0,
			AllowanceableBase: 0,
		})
	}
	return lines, nil
}

func bucketsOf(productLines []Line) ([]TaxCategory, []int64) {
	sums := make(map[TaxCategory]int64, 3)
	for _, l := range productLines {
		sums[l.TaxCategory] += l.NetAmount
	}
	cats := make([]TaxCategory, 0, len(sums))
	for c, v := range sums {
		if v > 0 {
			cats = append(cats, c)
		}
	}
	sort.Slice(cats, func(a, b int) bool { return cats[a] < cats[b] })
	gross := make([]int64, len(cats))
	for i, c := range cats {
		gross[i] = sums[c]
	}
	return cats, gross
}
