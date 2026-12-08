package domain

import "sort"

const B2CBuyerIdentifier = "0000000000"

const (
	TaxRateLiteral = "0.05"

	DetailVatInclusive = 1

	TaxRateBps = 500

	DetailAmountRoundOn = 1
)

type Header struct {
	SalesAmount        int64
	FreeTaxSalesAmount int64
	ZeroTaxSalesAmount int64
	TaxAmount          int64
	TotalAmount        int64

	TaxType           TaxCategory
	TaxRate           string
	DetailVat         int
	DetailAmountRound int
}

func IsB2B(buyerIdentifier string) bool {
	return buyerIdentifier != "" && buyerIdentifier != B2CBuyerIdentifier
}

func BuildHeader(lines []Line, buyerIdentifier string) Header {
	var g, z, fx int64
	seen := make(map[TaxCategory]struct{}, 3)
	for _, l := range lines {
		if !l.Emitted() {
			continue
		}
		seen[l.TaxCategory] = struct{}{}
		switch l.TaxCategory {
		case TaxCategoryTaxable:
			g += l.NetAmount
		case TaxCategoryZeroRate:
			z += l.NetAmount
		case TaxCategoryExempt:
			fx += l.NetAmount
		}
	}

	h := Header{
		FreeTaxSalesAmount: fx,
		ZeroTaxSalesAmount: z,
		TaxType:            HeaderTaxType(lines),
		TaxRate:            TaxRateLiteral,
		DetailVat:          DetailVatInclusive,
		DetailAmountRound:  DetailAmountRoundOn,
	}
	if IsB2B(buyerIdentifier) {
		h.TaxAmount = TaxOf(g)
		h.SalesAmount = g - h.TaxAmount
	} else {
		h.TaxAmount = 0
		h.SalesAmount = g
	}
	h.TotalAmount = h.SalesAmount + h.FreeTaxSalesAmount + h.ZeroTaxSalesAmount + h.TaxAmount
	return h
}

func HeaderTaxType(lines []Line) TaxCategory {
	set := TaxCategorySet(lines)
	switch len(set) {
	case 0:
		return 0
	case 1:
		return set[0]
	default:
		return TaxCategoryMixed
	}
}

func TaxCategorySet(lines []Line) []TaxCategory {
	seen := make(map[TaxCategory]struct{}, 3)
	for _, l := range lines {
		if l.Emitted() {
			seen[l.TaxCategory] = struct{}{}
		}
	}
	out := make([]TaxCategory, 0, len(seen))
	for c := range seen {
		out = append(out, c)
	}
	sort.Slice(out, func(a, b int) bool { return out[a] < out[b] })
	return out
}

func SumNetAmount(lines []Line) int64 {
	var sum int64
	for _, l := range lines {
		sum += l.NetAmount
	}
	return sum
}

func SumAllowanceableBase(lines []Line) int64 {
	var sum int64
	for _, l := range lines {
		if l.LineType == lineTypeDiscount {
			continue
		}
		sum += l.AllowanceableBase
	}
	return sum
}
