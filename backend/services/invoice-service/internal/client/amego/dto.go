package amego

import (
	"bytes"
	"encoding/json"
	"fmt"
)

const (
	EndpointIssue           = "/json/f0401"
	EndpointVoid            = "/json/f0501"
	EndpointAllowance       = "/json/g0401"
	EndpointVoidAllowance   = "/json/g0501"
	EndpointInvoiceQuery    = "/json/invoice_query"
	EndpointInvoiceList     = "/json/invoice_list"
	EndpointInvoiceFile     = "/json/invoice_file"
	EndpointInvoiceStatus   = "/json/invoice_status"
	EndpointAllowanceQuery  = "/json/allowance_query"
	EndpointAllowanceStatus = "/json/allowance_status"
	EndpointBarcode         = "/json/barcode"
	EndpointBanQuery        = "/json/ban_query"
	EndpointTrackAll        = "/json/track_all"
	EndpointTrackStatus     = "/json/track_status"
	EndpointServerTime      = "/json/time"
)

func Endpoints() []string {
	return []string{
		EndpointIssue, EndpointVoid, EndpointAllowance, EndpointVoidAllowance,
		EndpointInvoiceQuery, EndpointInvoiceList, EndpointInvoiceFile, EndpointInvoiceStatus,
		EndpointAllowanceQuery, EndpointAllowanceStatus, EndpointBarcode, EndpointBanQuery,
		EndpointTrackAll, EndpointTrackStatus, EndpointServerTime,
	}
}

func unmarshalScalar(b []byte) (string, error) {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		return "", nil
	}
	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return "", fmt.Errorf("amego: decode scalar string: %w", err)
		}
		return s, nil
	}
	return string(b), nil
}

type providerCode string

func (p *providerCode) UnmarshalJSON(b []byte) error {
	s, err := unmarshalScalar(b)
	if err != nil {
		return err
	}
	*p = providerCode(s)
	return nil
}

type flexString string

func (f *flexString) UnmarshalJSON(b []byte) error {
	s, err := unmarshalScalar(b)
	if err != nil {
		return err
	}
	*f = flexString(s)
	return nil
}

type stdEnvelope struct {
	Code providerCode    `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

type pageEnvelope struct {
	Code      providerCode    `json:"code"`
	Msg       string          `json:"msg"`
	PageTotal int             `json:"page_total"`
	PageNow   int             `json:"page_now"`
	DataTotal int             `json:"data_total"`
	Data      json.RawMessage `json:"data"`
}

type issueEnvelope struct {
	Code          providerCode `json:"code"`
	Msg           string       `json:"msg"`
	InvoiceNumber string       `json:"invoice_number"`
	InvoiceTime   int64        `json:"invoice_time"`
	RandomNumber  string       `json:"random_number"`
	Barcode       string       `json:"barcode"`
	QRCodeLeft    string       `json:"qrcode_left"`
	QRCodeRight   string       `json:"qrcode_right"`
	Base64Data    string       `json:"base64_data"`
}

type timeEnvelope struct {
	Timestamp int64  `json:"timestamp"`
	Text      string `json:"text"`
}

type IssueProductItem struct {
	Description string `json:"Description"`
	Quantity    string `json:"Quantity"`
	UnitPrice   string `json:"UnitPrice"`
	Amount      string `json:"Amount"`
	Unit        string `json:"Unit,omitempty"`
	Remark      string `json:"Remark"`
	TaxType     string `json:"TaxType"`
}

type IssueRequest struct {
	OrderID              string             `json:"OrderId"`
	TrackAPICode         string             `json:"TrackApiCode,omitempty"`
	BuyerIdentifier      string             `json:"BuyerIdentifier"`
	BuyerName            string             `json:"BuyerName"`
	BuyerAddress         string             `json:"BuyerAddress"`
	BuyerTelephoneNumber string             `json:"BuyerTelephoneNumber"`
	BuyerEmailAddress    string             `json:"BuyerEmailAddress"`
	MainRemark           string             `json:"MainRemark"`
	CarrierType          string             `json:"CarrierType"`
	CarrierID1           string             `json:"CarrierId1"`
	CarrierID2           string             `json:"CarrierId2"`
	NPOBAN               string             `json:"NPOBAN"`
	ProductItem          []IssueProductItem `json:"ProductItem"`
	SalesAmount          string             `json:"SalesAmount"`
	FreeTaxSalesAmount   string             `json:"FreeTaxSalesAmount"`
	ZeroTaxSalesAmount   string             `json:"ZeroTaxSalesAmount"`
	TaxType              string             `json:"TaxType"`
	TaxRate              string             `json:"TaxRate"`
	TaxAmount            string             `json:"TaxAmount"`
	TotalAmount          string             `json:"TotalAmount"`
	CustomsClearanceMark string             `json:"CustomsClearanceMark,omitempty"`
	ZeroTaxRateReason    string             `json:"ZeroTaxRateReason,omitempty"`
	DetailVat            string             `json:"DetailVat,omitempty"`
	DetailAmountRound    string             `json:"DetailAmountRound,omitempty"`
}

type VoidRequest struct {
	CancelInvoiceNumber string `json:"CancelInvoiceNumber"`
	CancelReason        string `json:"CancelReason,omitempty"`
}

type AllowanceProductItem struct {
	OriginalInvoiceNumber string `json:"OriginalInvoiceNumber"`
	OriginalInvoiceDate   string `json:"OriginalInvoiceDate"`
	OriginalDescription   string `json:"OriginalDescription"`
	Quantity              string `json:"Quantity"`
	UnitPrice             string `json:"UnitPrice"`
	Amount                string `json:"Amount"`
	Tax                   string `json:"Tax"`
	TaxType               string `json:"TaxType"`
}

type AllowanceRequest struct {
	AllowanceNumber      string                 `json:"AllowanceNumber"`
	AllowanceDate        string                 `json:"AllowanceDate"`
	AllowanceType        string                 `json:"AllowanceType"`
	BuyerIdentifier      string                 `json:"BuyerIdentifier"`
	BuyerName            string                 `json:"BuyerName"`
	BuyerAddress         string                 `json:"BuyerAddress"`
	BuyerTelephoneNumber string                 `json:"BuyerTelephoneNumber"`
	BuyerEmailAddress    string                 `json:"BuyerEmailAddress"`
	ProductItem          []AllowanceProductItem `json:"ProductItem"`
	TaxAmount            string                 `json:"TaxAmount"`
	TotalAmount          string                 `json:"TotalAmount"`
}

type VoidAllowanceRequest struct {
	CancelAllowanceNumber string `json:"CancelAllowanceNumber"`
}

type ListRequest struct {
	DateSelect int    `json:"date_select"`
	DateStart  string `json:"date_start"`
	DateEnd    string `json:"date_end"`
	Limit      int    `json:"limit,omitempty"`
	Page       int    `json:"page,omitempty"`
}

type FileRequest struct {
	Type          string `json:"type"`
	OrderID       string `json:"order_id,omitempty"`
	InvoiceNumber string `json:"invoice_number,omitempty"`
	DownloadStyle int    `json:"download_style"`
}

type IssueResult struct {
	InvoiceNumber string
	InvoiceTime   int64
	RandomNumber  string
	Barcode       string
	QRCodeLeft    string
	QRCodeRight   string
}

type VoidAccepted struct {
	Accepted bool
}

type AllowanceResult struct {
	AllowanceNumber string
	Accepted        bool
}

type InvoiceProductItem struct {
	TaxType     int     `json:"tax_type"`
	Description string  `json:"description"`
	UnitPrice   float64 `json:"unit_price"`
	Quantity    float64 `json:"quantity"`
	Unit        string  `json:"unit"`
	Amount      float64 `json:"amount"`
	Remark      string  `json:"remark"`
}

type InvoiceWait struct {
	InvoiceType string `json:"invoice_type"`
	CreateDate  int64  `json:"create_date"`
}

type InvoiceAllowanceRef struct {
	InvoiceType     flexString `json:"invoice_type"`
	InvoiceStatus   int        `json:"invoice_status"`
	AllowanceType   flexString `json:"allowance_type"`
	AllowanceNumber string     `json:"allowance_number"`
	AllowanceDate   flexString `json:"allowance_date"`
	TaxAmount       int64      `json:"tax_amount"`
	TotalAmount     int64      `json:"total_amount"`
}

type InvoiceDetail struct {
	InvoiceNumber   string                `json:"invoice_number"`
	InvoiceType     string                `json:"invoice_type"`
	InvoiceStatus   int                   `json:"invoice_status"`
	InvoiceDate     flexString            `json:"invoice_date"`
	InvoiceTime     string                `json:"invoice_time"`
	BuyerIdentifier string                `json:"buyer_identifier"`
	BuyerName       string                `json:"buyer_name"`
	SalesAmount     int64                 `json:"sales_amount"`
	FreeTaxAmount   int64                 `json:"free_tax_sales_amount"`
	ZeroTaxAmount   int64                 `json:"zero_tax_sales_amount"`
	TaxType         int                   `json:"tax_type"`
	TaxRate         string                `json:"tax_rate"`
	TaxAmount       int64                 `json:"tax_amount"`
	TotalAmount     int64                 `json:"total_amount"`
	RandomNumber    string                `json:"random_number"`
	CarrierType     string                `json:"carrier_type"`
	CarrierID1      string                `json:"carrier_id1"`
	CarrierID2      string                `json:"carrier_id2"`
	NPOBAN          string                `json:"npoban"`
	CancelDate      int64                 `json:"cancel_date"`
	OrderID         string                `json:"order_id"`
	CreateDate      int64                 `json:"create_date"`
	ProductItem     []InvoiceProductItem  `json:"product_item"`
	Wait            []InvoiceWait         `json:"wait"`
	Allowance       []InvoiceAllowanceRef `json:"allowance"`
}

type InvoiceSummary struct {
	InvoiceNumber string     `json:"invoice_number"`
	InvoiceType   string     `json:"invoice_type"`
	InvoiceStatus int        `json:"invoice_status"`
	InvoiceDate   flexString `json:"invoice_date"`
	InvoiceTime   string     `json:"invoice_time"`
	TotalAmount   int64      `json:"total_amount"`
	RandomNumber  string     `json:"random_number"`
	OrderID       string     `json:"order_id"`
	CreateDate    int64      `json:"create_date"`
}

type InvoicePage struct {
	PageTotal int
	PageNow   int
	DataTotal int
	Records   []InvoiceSummary
}

type AllowanceDetailItem struct {
	OriginalInvoiceNumber string     `json:"original_invoice_number"`
	OriginalInvoiceDate   flexString `json:"original_invoice_date"`
	TaxType               int        `json:"tax_type"`
	Description           string     `json:"description"`
	UnitPrice             float64    `json:"unit_price"`
	Quantity              float64    `json:"quantity"`
	Unit                  string     `json:"unit"`
	Amount                float64    `json:"amount"`
	Tax                   int64      `json:"tax"`
}

type AllowanceDetail struct {
	AllowanceNumber string                `json:"allowance_number"`
	InvoiceType     string                `json:"invoice_type"`
	InvoiceStatus   int                   `json:"invoice_status"`
	AllowanceDate   flexString            `json:"allowance_date"`
	AllowanceType   flexString            `json:"allowance_type"`
	BuyerIdentifier string                `json:"buyer_identifier"`
	BuyerName       string                `json:"buyer_name"`
	TaxAmount       int64                 `json:"tax_amount"`
	TotalAmount     int64                 `json:"total_amount"`
	CancelDate      int64                 `json:"cancel_date"`
	CreateDate      int64                 `json:"create_date"`
	ProductItem     []AllowanceDetailItem `json:"product_item"`
	Wait            []InvoiceWait         `json:"wait"`
}

type UploadStatus struct {
	Number      string
	Type        string
	Status      int
	TotalAmount int64
	TaxAmount   int64
}

type Track struct {
	Layer        int     `json:"layer"`
	Category     int     `json:"category"`
	Code         string  `json:"code"`
	Start        string  `json:"start"`
	End          string  `json:"end"`
	Now          string  `json:"now"`
	TotalBooklet int     `json:"total_booklet"`
	Remark       string  `json:"remark"`
	TrackAPICode string  `json:"TrackApiCode"`
	Source       int     `json:"source"`
	Status       int     `json:"status"`
	Data         []Track `json:"data"`
}

type TrackBalance struct {
	Code         string `json:"code"`
	Start        string `json:"start"`
	End          string `json:"end"`
	Now          string `json:"now"`
	TotalBooklet int    `json:"total_booklet"`
	UsedBooklet  int    `json:"used_booklet"`
	Status       int    `json:"status"`
}
