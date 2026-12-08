package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
)

func ProviderRequestNoForOrder(orderNo string, snapshotVersion, issueAttemptSeq int32) string {
	return fmt.Sprintf("%s-%d-%d", orderNo, snapshotVersion, issueAttemptSeq)
}

func ProviderRequestNoForManual(documentID int64) string {
	return fmt.Sprintf("MAN-%d", documentID)
}

func OperationKeyFor(operationType string, documentID, adjustmentID int64, issueAttemptSeq int32, queryRound int32) (string, bool) {
	switch operationType {
	case codemeta.InvoiceOperationTypeIssue.Value:
		return fmt.Sprintf("issue:%d:%d", documentID, issueAttemptSeq), true
	case codemeta.InvoiceOperationTypeReissue.Value:
		return fmt.Sprintf("reissue:%d:%d", documentID, issueAttemptSeq), true
	case codemeta.InvoiceOperationTypeQuery.Value:
		return fmt.Sprintf("query:%d:%d:%d", documentID, issueAttemptSeq, queryRound), true
	case codemeta.InvoiceOperationTypeVoid.Value:
		return fmt.Sprintf("void:%d", adjustmentID), true
	case codemeta.InvoiceOperationTypeAllowance.Value:
		return fmt.Sprintf("allowance:%d", adjustmentID), true
	case codemeta.InvoiceOperationTypeVoidAllowance.Value:
		return fmt.Sprintf("void_allowance:%d", adjustmentID), true
	default:
		return "", false
	}
}

func RequestSnapshotHash(d *IssueDraft) string {
	if d == nil {
		return ""
	}
	type hashLine struct {
		Seq  int32  `json:"seq"`
		Type string `json:"type"`
		Desc string `json:"desc"`
		Qty  int32  `json:"qty"`
		Unit int64  `json:"unit"`
		Net  int64  `json:"net"`
		Tax  int16  `json:"tax"`
	}
	payload := struct {
		Buyer    string     `json:"buyer"`
		Carrier  string     `json:"carrier"`
		CarrierV string     `json:"carrier_value"`
		Donation string     `json:"donation"`
		Sales    int64      `json:"sales"`
		Free     int64      `json:"free"`
		Zero     int64      `json:"zero"`
		Tax      int64      `json:"tax"`
		Total    int64      `json:"total"`
		TaxType  int16      `json:"tax_type"`
		Items    []hashLine `json:"items"`
	}{
		Buyer:    d.BuyerIdentifier,
		Carrier:  d.CarrierType,
		CarrierV: d.CarrierValue,
		Donation: d.DonationCode,
		Sales:    d.Header.SalesAmount,
		Free:     d.Header.FreeTaxSalesAmount,
		Zero:     d.Header.ZeroTaxSalesAmount,
		Tax:      d.Header.TaxAmount,
		Total:    d.Header.TotalAmount,
		TaxType:  int16(d.Header.TaxType),
	}
	for _, l := range d.Items {
		payload.Items = append(payload.Items, hashLine{
			Seq: l.LineSeq, Type: l.LineType, Desc: l.Description,
			Qty: l.Quantity, Unit: l.UnitPrice, Net: l.NetAmount, Tax: int16(l.TaxCategory),
		})
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return "unmarshalable"
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func IsBusinessTaxID(s string) bool {
	if len(s) != 8 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
