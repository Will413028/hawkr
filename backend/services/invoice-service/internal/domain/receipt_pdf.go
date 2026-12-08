package domain

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
)

const ReceiptLayoutVersion = "2026-09-02"

const ReceiptNotInvoiceNotice = "本收據非統一發票，出據人依法免用統一發票（統一發票使用辦法第 4 條第 1 項第 1 款）。"

type ReceiptSeller struct {
	LegalName string
	TaxID     string
	Address   string
}

type ReceiptLine struct {
	Name      string
	Quantity  int32
	UnitPrice int64
	Amount    int64
}

type ReceiptData struct {
	ReceiptNo   string
	OrderNo     string
	IssuedAt    time.Time
	Seller      ReceiptSeller
	Lines       []ReceiptLine
	TotalAmount int64
}

type ReceiptRenderer struct{ fontTTF []byte }

func NewReceiptRenderer(fontTTF []byte) (*ReceiptRenderer, error) {
	if len(fontTTF) == 0 {
		return nil, fmt.Errorf("invoice: receipt renderer needs a TTF font (got 0 bytes)")
	}
	return &ReceiptRenderer{fontTTF: fontTTF}, nil
}

func (r *ReceiptRenderer) Render(d ReceiptData) ([]byte, error) {
	if d.ReceiptNo == "" {
		return nil, fmt.Errorf("invoice: receipt needs a receipt_no")
	}
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.AddUTF8FontFromBytes("cjk", "", r.fontTTF)
	pdf.SetFont("cjk", "", 12)
	pdf.SetMargins(20, 20, 20)
	pdf.AddPage()

	pdf.SetTitle("購買證明收據 "+d.ReceiptNo, true)
	pdf.SetSubject("layout="+ReceiptLayoutVersion, false)

	pdf.SetFontSize(18)
	pdf.CellFormat(0, 12, "購買證明收據", "", 1, "C", false, 0, "")
	pdf.Ln(6)

	pdf.SetFontSize(11)
	sellerName := d.Seller.LegalName
	row(pdf, "出據人（銷售人）", sellerName)
	if d.Seller.TaxID != "" {
		row(pdf, "統一編號", d.Seller.TaxID)
	}
	if d.Seller.Address != "" {
		row(pdf, "營業地址", d.Seller.Address)
	}
	row(pdf, "買受人", "消費者")
	row(pdf, "收據編號", d.ReceiptNo)
	row(pdf, "訂單編號", d.OrderNo)
	row(pdf, "開立日期", d.IssuedAt.Format("2006-01-02"))
	pdf.Ln(4)

	pdf.SetFontSize(10)
	pdf.CellFormat(90, 8, "品名", "1", 0, "C", false, 0, "")
	pdf.CellFormat(20, 8, "數量", "1", 0, "C", false, 0, "")
	pdf.CellFormat(30, 8, "單價", "1", 0, "C", false, 0, "")
	pdf.CellFormat(30, 8, "小計", "1", 1, "C", false, 0, "")
	for _, l := range d.Lines {
		pdf.CellFormat(90, 8, l.Name, "1", 0, "L", false, 0, "")
		pdf.CellFormat(20, 8, strconv.FormatInt(int64(l.Quantity), 10), "1", 0, "R", false, 0, "")
		pdf.CellFormat(30, 8, money(l.UnitPrice), "1", 0, "R", false, 0, "")
		pdf.CellFormat(30, 8, money(l.Amount), "1", 1, "R", false, 0, "")
	}
	pdf.CellFormat(140, 8, "合計", "1", 0, "R", false, 0, "")
	pdf.CellFormat(30, 8, money(d.TotalAmount), "1", 1, "R", false, 0, "")
	pdf.Ln(6)

	pdf.SetFontSize(9)
	pdf.MultiCell(0, 5, ReceiptNotInvoiceNotice, "", "L", false)
	pdf.MultiCell(0, 5, "本收據由 Hawkr 平台依出據人授權代為產製並保存。", "", "L", false)

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("invoice: render receipt %s: %w", d.ReceiptNo, err)
	}
	out := buf.Bytes()
	if !bytes.HasPrefix(out, []byte("%PDF-")) {
		return nil, fmt.Errorf("invoice: rendered receipt %s is not a PDF (len=%d)", d.ReceiptNo, len(out))
	}
	return out, nil
}

func row(pdf *fpdf.Fpdf, label, value string) {
	pdf.CellFormat(40, 7, label, "", 0, "L", false, 0, "")
	pdf.CellFormat(0, 7, value, "", 1, "L", false, 0, "")
}

func money(v int64) string {
	s := strconv.FormatInt(v, 10)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}
