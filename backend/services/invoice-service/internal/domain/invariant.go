package domain

import (
	"fmt"
	"unicode/utf8"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
)

type InvariantCode string

type InvariantError struct {
	Code   InvariantCode
	Detail string
}

func (e *InvariantError) Error() string { return string(e.Code) + ": " + e.Detail }

func invariantErr(code string, format string, args ...any) *InvariantError {
	return &InvariantError{Code: InvariantCode(code), Detail: fmt.Sprintf(format, args...)}
}

var (
	CodeAmountMismatch          = codemeta.InvoiceManualReasonAmountMismatch.Value
	CodeTaxSplitMismatch        = codemeta.InvoiceManualReasonTaxSplitMismatch.Value
	CodeNegativeHeaderAmount    = codemeta.InvoiceManualReasonNegativeHeaderAmount.Value
	CodeNegativeBucket          = codemeta.InvoiceManualReasonNegativeBucket.Value
	CodeLineSignInvalid         = codemeta.InvoiceManualReasonLineSignInvalid.Value
	CodeZeroLineEmitted         = codemeta.InvoiceManualReasonZeroLineEmitted.Value
	CodeB2CTaxNotZero           = codemeta.InvoiceManualReasonB2cTaxNotZero.Value
	CodeB2BTaxMiscalc           = codemeta.InvoiceManualReasonB2bTaxMiscalc.Value
	CodeHeaderTaxTypeMismatch   = codemeta.InvoiceManualReasonHeaderTaxtypeMismatch.Value
	CodeZeroRateNotSupported    = codemeta.InvoiceManualReasonZeroRateNotSupported.Value
	CodeB2BMixedTaxUnverified   = codemeta.InvoiceManualReasonB2bMixedTaxUnverified.Value
	CodeLineCountInvalid        = codemeta.InvoiceManualReasonLineCountInvalid.Value
	CodeDescriptionInvalid      = codemeta.InvoiceManualReasonDescriptionInvalid.Value
	CodeDetailVatInvalid        = codemeta.InvoiceManualReasonDetailVatInvalid.Value
	CodeBuyerInfoConflict       = codemeta.InvoiceManualReasonBuyerInfoConflict.Value
	CodeAllowanceSplitMismatch  = codemeta.InvoiceManualReasonAllowanceSplitMismatch.Value
	CodeAllowanceExceedsInvoice = codemeta.InvoiceManualReasonAllowanceExceedsInvoice.Value
	CodeAllowanceTaxMismatch    = codemeta.InvoiceManualReasonAllowanceTaxMismatch.Value
	CodeAllowanceMultiInvoice   = codemeta.InvoiceManualReasonAllowanceMultiInvoice.Value
	CodeAmountExceedsLimit      = codemeta.InvoiceManualReasonAmountExceedsLimit.Value
	CodeSubtotalMismatch        = codemeta.InvoiceManualReasonSubtotalMismatch.Value
	CodePlatformFundedDiscount  = codemeta.InvoiceManualReasonPlatformFundedDiscount.Value
	CodeAllowanceBaseMismatch   = codemeta.InvoiceManualReasonAllowanceBaseMismatch.Value
)

const AmegoLineCountMax = 9999

type IssueDraft struct {
	Order  OrderSnapshot
	Lines  []Line
	Items  []Line
	Header Header

	BuyerIdentifier string
	CarrierType     string
	CarrierValue    string
	DonationCode    string
}

func NewIssueDraft(snap OrderSnapshot, resolver TaxCategoryResolver, buyerIdentifier string) (*IssueDraft, error) {
	lines, err := BuildLines(snap, resolver)
	if err != nil {
		return nil, err
	}
	items := EmittedLines(lines)
	return &IssueDraft{
		Order:           snap,
		Lines:           lines,
		Items:           items,
		Header:          BuildHeader(lines, buyerIdentifier),
		BuyerIdentifier: buyerIdentifier,
	}, nil
}

func (d *IssueDraft) Validate() error {
	h := d.Header

	if sum := SumNetAmount(d.Lines); sum != h.TotalAmount || h.TotalAmount != d.Order.TotalActualAmount {
		return invariantErr(CodeAmountMismatch,
			"sum(lines)=%d header.total=%d order.total_actual=%d", sum, h.TotalAmount, d.Order.TotalActualAmount)
	}

	if got := h.SalesAmount + h.FreeTaxSalesAmount + h.ZeroTaxSalesAmount + h.TaxAmount; got != h.TotalAmount {
		return invariantErr(CodeTaxSplitMismatch,
			"sales=%d free=%d zero=%d tax=%d sum=%d total=%d",
			h.SalesAmount, h.FreeTaxSalesAmount, h.ZeroTaxSalesAmount, h.TaxAmount, got, h.TotalAmount)
	}

	if h.SalesAmount < 0 || h.FreeTaxSalesAmount < 0 || h.ZeroTaxSalesAmount < 0 || h.TotalAmount <= 0 {
		return invariantErr(CodeNegativeHeaderAmount,
			"sales=%d free=%d zero=%d total=%d", h.SalesAmount, h.FreeTaxSalesAmount, h.ZeroTaxSalesAmount, h.TotalAmount)
	}

	buckets := map[TaxCategory]int64{}
	for _, l := range d.Items {
		buckets[l.TaxCategory] += l.NetAmount
	}
	for _, c := range []TaxCategory{TaxCategoryTaxable, TaxCategoryZeroRate, TaxCategoryExempt} {
		if v, ok := buckets[c]; ok && v < 0 {
			return invariantErr(CodeNegativeBucket, "tax category %d bucket sum=%d", int16(c), v)
		}
	}

	for _, l := range d.Lines {
		switch l.LineType {
		case lineTypeProduct, lineTypeShipping:
			if l.NetAmount < 0 {
				return invariantErr(CodeLineSignInvalid, "line_seq=%d type=%s net=%d", l.LineSeq, l.LineType, l.NetAmount)
			}
		case lineTypeDiscount:
			if l.NetAmount >= 0 {
				return invariantErr(CodeLineSignInvalid, "line_seq=%d type=%s net=%d", l.LineSeq, l.LineType, l.NetAmount)
			}
		default:
			return invariantErr(CodeLineSignInvalid, "line_seq=%d unknown line_type=%q", l.LineSeq, l.LineType)
		}
	}

	for _, l := range d.Items {
		if l.NetAmount == 0 {
			return invariantErr(CodeZeroLineEmitted, "line_seq=%d has zero gross but is emitted", l.LineSeq)
		}
	}

	var g int64
	for _, l := range d.Items {
		if l.TaxCategory == TaxCategoryTaxable {
			g += l.NetAmount
		}
	}
	if IsB2B(d.BuyerIdentifier) {
		wantTax := TaxOf(g)
		if h.TaxAmount != wantTax || h.SalesAmount != g-wantTax {
			return invariantErr(CodeB2BTaxMiscalc,
				"taxable_gross=%d want_tax=%d got_tax=%d want_sales=%d got_sales=%d",
				g, wantTax, h.TaxAmount, g-wantTax, h.SalesAmount)
		}
	} else if h.TaxAmount != 0 {
		return invariantErr(CodeB2CTaxNotZero, "b2c tax_amount=%d", h.TaxAmount)
	}

	for _, l := range d.Lines {
		if !l.TaxCategory.IsLineLevel() {
			return invariantErr(CodeHeaderTaxTypeMismatch,
				"line_seq=%d tax_category=%d is not line-level (9 only allowed on header)", l.LineSeq, int16(l.TaxCategory))
		}
	}
	if want := HeaderTaxType(d.Items); h.TaxType != want {
		return invariantErr(CodeHeaderTaxTypeMismatch, "header tax_type=%d want=%d", int16(h.TaxType), int16(want))
	}

	set := TaxCategorySet(d.Items)

	for _, c := range set {
		if c == TaxCategoryZeroRate {
			return invariantErr(CodeZeroRateNotSupported, "zero-rated line present")
		}
	}

	if IsB2B(d.BuyerIdentifier) && len(set) > 1 {
		return invariantErr(CodeB2BMixedTaxUnverified, "b2b with %d tax categories", len(set))
	}

	if len(d.Items) < 1 || len(d.Items) > AmegoLineCountMax {
		return invariantErr(CodeLineCountInvalid, "emitted line count=%d", len(d.Items))
	}

	for _, l := range d.Items {
		if l.Description == "" {
			return invariantErr(CodeDescriptionInvalid, "line_seq=%d empty description", l.LineSeq)
		}
		if n := utf8.RuneCountInString(l.Description); n > DescriptionMaxRunes {
			return invariantErr(CodeDescriptionInvalid, "line_seq=%d description rune count=%d", l.LineSeq, n)
		}
	}

	if h.DetailVat != DetailVatInclusive {
		return invariantErr(CodeDetailVatInvalid, "detail_vat=%d", h.DetailVat)
	}

	picked := 0
	if IsB2B(d.BuyerIdentifier) {
		picked++
	}
	if d.CarrierValue != "" {
		picked++
	}
	if d.DonationCode != "" {
		picked++
	}
	if picked > 1 {
		return invariantErr(CodeBuyerInfoConflict,
			"buyer_identifier=%q carrier=%q donation=%q", d.BuyerIdentifier, d.CarrierType, d.DonationCode)
	}

	if h.TotalAmount > MaxAmount {
		return invariantErr(CodeAmountExceedsLimit, "total=%d max=%d", h.TotalAmount, MaxAmount)
	}

	var subtotal int64
	for _, it := range d.Order.Items {
		subtotal += int64(it.Quantity) * it.UnitPrice
	}
	if subtotal != d.Order.TotalOriginalAmount {
		return invariantErr(CodeSubtotalMismatch,
			"sum(unit_price*qty)=%d total_original_amount=%d", subtotal, d.Order.TotalOriginalAmount)
	}

	if d.Order.DiscountAmount > 0 && d.Order.DiscountFunding != DiscountFundingSeller {
		return invariantErr(CodePlatformFundedDiscount,
			"discount=%d funding=%d", d.Order.DiscountAmount, int(d.Order.DiscountFunding))
	}

	if base := SumAllowanceableBase(d.Lines); base != h.TotalAmount {
		return invariantErr(CodeAllowanceBaseMismatch, "sum(allowanceable_base)=%d total=%d", base, h.TotalAmount)
	}

	return nil
}
