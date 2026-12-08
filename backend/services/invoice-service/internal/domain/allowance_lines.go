package domain

import (
	"fmt"
	"sort"
)

type AllowanceLine struct {
	SourceLineSeq         int32
	OriginalDescription   string
	OriginalInvoiceNumber string
	OriginalInvoiceDate   string
	TaxCategory           TaxCategory

	Quantity  int32
	UnitPrice int64
	Amount    int64
	Tax       int64

	GrossAmount int64
}

type AllowanceContext struct {
	DocumentTotalAmount    int64
	DocumentTaxAmount      int64
	ExistingAllowanceTotal int64
	ProviderInvoiceNo      string
	InvoiceDateTaipeiYmd   string

	B2CSplitTax bool
}

type AllowanceDraft struct {
	Context      AllowanceContext
	RefundAmount int64
	Lines        []AllowanceLine

	TaxAmount   int64
	TotalAmount int64

	IsFullAllowance bool
}

func AllowanceBaseOf(lines []Line) (idx []int, base []int64) {
	for i, l := range lines {
		if l.LineType == lineTypeDiscount {
			continue
		}
		idx = append(idx, i)
		base = append(base, l.AllowanceableBase-l.AllowancedAmount)
	}
	return idx, base
}

func BuildAllowanceDraft(docLines []Line, refundAmount int64, ctx AllowanceContext) (*AllowanceDraft, error) {
	if refundAmount <= 0 {
		return nil, fmt.Errorf("invoice: allowance refund amount must be positive, got %d", refundAmount)
	}
	idx, base := AllowanceBaseOf(docLines)

	var totalBase int64
	for _, b := range base {
		totalBase += b
	}
	if refundAmount > totalBase {
		return nil, invariantErr(CodeAllowanceExceedsInvoice,
			"refund=%d exceeds remaining base=%d", refundAmount, totalBase)
	}

	alloc, err := AllocateLargestRemainder(base, refundAmount)
	if err != nil {
		return nil, fmt.Errorf("invoice: allowance allocation: %w", err)
	}

	d := &AllowanceDraft{
		Context:         ctx,
		RefundAmount:    refundAmount,
		IsFullAllowance: ctx.ExistingAllowanceTotal+refundAmount == ctx.DocumentTotalAmount,
	}
	splitTax := ctx.DocumentTaxAmount > 0 || ctx.B2CSplitTax
	for k, i := range idx {
		a := alloc[k]
		if a == 0 {
			continue
		}
		l := docLines[i]
		al := AllowanceLine{
			SourceLineSeq:         l.LineSeq,
			OriginalDescription:   l.Description,
			OriginalInvoiceNumber: ctx.ProviderInvoiceNo,
			OriginalInvoiceDate:   ctx.InvoiceDateTaipeiYmd,
			TaxCategory:           l.TaxCategory,
			Quantity:              1,
			GrossAmount:           a,
		}
		if l.TaxCategory == TaxCategoryTaxable && splitTax {
			al.Amount = Untax(a)
			al.Tax = a - al.Amount
		} else {
			al.Amount = a
			al.Tax = 0
		}
		al.UnitPrice = al.Amount
		d.Lines = append(d.Lines, al)
	}

	if err := d.absorbFullAllowanceRounding(); err != nil {
		return nil, err
	}
	d.recomputeHeader()
	return d, nil
}

func (d *AllowanceDraft) absorbFullAllowanceRounding() error {
	if !d.IsFullAllowance || d.Context.DocumentTaxAmount <= 0 {
		return nil
	}
	var sumTax int64
	for _, l := range d.Lines {
		sumTax += l.Tax
	}
	delta := d.Context.DocumentTaxAmount - sumTax
	if delta == 0 {
		return nil
	}

	target := -1
	for i, l := range d.Lines {
		if l.TaxCategory != TaxCategoryTaxable {
			continue
		}
		if target < 0 {
			target = i
			continue
		}
		t := d.Lines[target]
		if l.GrossAmount > t.GrossAmount || (l.GrossAmount == t.GrossAmount && l.SourceLineSeq > t.SourceLineSeq) {
			target = i
		}
	}
	if target < 0 {
		return invariantErr(CodeAllowanceTaxMismatch,
			"tax delta=%d but no taxable allowance line to absorb it", delta)
	}

	if d.Lines[target].Amount-delta < 0 || d.Lines[target].Tax+delta < 0 {
		return invariantErr(CodeAllowanceTaxMismatch,
			"absorbing delta=%d on line_seq=%d would make amount=%d tax=%d negative",
			delta, d.Lines[target].SourceLineSeq, d.Lines[target].Amount-delta, d.Lines[target].Tax+delta)
	}
	d.Lines[target].Tax += delta
	d.Lines[target].Amount -= delta
	d.Lines[target].UnitPrice = d.Lines[target].Amount
	return nil
}

func (d *AllowanceDraft) recomputeHeader() {
	d.TaxAmount, d.TotalAmount = 0, 0
	for _, l := range d.Lines {
		d.TaxAmount += l.Tax
		d.TotalAmount += l.Amount
	}
}

func (d *AllowanceDraft) Validate() error {
	if got := d.TaxAmount + d.TotalAmount; got != d.RefundAmount {
		return invariantErr(CodeAllowanceSplitMismatch,
			"tax=%d total=%d sum=%d refund=%d", d.TaxAmount, d.TotalAmount, got, d.RefundAmount)
	}

	if cum := d.Context.ExistingAllowanceTotal + d.RefundAmount; cum > d.Context.DocumentTotalAmount {
		return invariantErr(CodeAllowanceExceedsInvoice,
			"cumulative=%d document_total=%d", cum, d.Context.DocumentTotalAmount)
	}

	for _, l := range d.Lines {
		if l.Amount < 0 || l.Tax < 0 {
			return invariantErr(CodeAllowanceTaxMismatch,
				"line_seq=%d amount=%d tax=%d", l.SourceLineSeq, l.Amount, l.Tax)
		}
	}
	if d.IsFullAllowance && d.Context.DocumentTaxAmount > 0 && d.TaxAmount != d.Context.DocumentTaxAmount {
		return invariantErr(CodeAllowanceTaxMismatch,
			"full allowance tax=%d document tax=%d", d.TaxAmount, d.Context.DocumentTaxAmount)
	}

	seen := map[string]struct{}{}
	for _, l := range d.Lines {
		if l.OriginalInvoiceNumber == "" {
			return invariantErr(CodeAllowanceMultiInvoice, "line_seq=%d has empty original invoice number", l.SourceLineSeq)
		}
		seen[l.OriginalInvoiceNumber] = struct{}{}
	}
	if len(seen) != 1 {
		nos := make([]string, 0, len(seen))
		for n := range seen {
			nos = append(nos, n)
		}
		sort.Strings(nos)
		return invariantErr(CodeAllowanceMultiInvoice, "allowance spans %d invoices: %v", len(seen), nos)
	}
	return nil
}
