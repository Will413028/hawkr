package model

import (
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const (
	ReturnRespondWindow   = 3 * 24 * time.Hour
	ShipBackWindow        = 7 * 24 * time.Hour
	ReturnConfirmGrace    = 7 * 24 * time.Hour
	ReturnConfirmExtended = 14 * 24 * time.Hour
	MaxReturnRequests     = 2
	MaxNotReceivedReports = 2
	MaxAfterSaleEvidence  = 3

	DefaultAfterSalePageSize = 20
	MaxAfterSalePageSize     = 50
)

type AfterSaleType string

const (
	AfterSaleReturn      AfterSaleType = "RETURN"
	AfterSaleNotReceived AfterSaleType = "NOT_RECEIVED"
)

func (r ReturnReasonCode) Valid() bool {
	return slices.Contains([]ReturnReasonCode{ReturnReasonDefective, ReturnReasonWrongItem, ReturnReasonNotAsDescribed, ReturnReasonChangeOfMind, ReturnReasonOther}, r)
}

func (r ReturnReasonCode) SellerPaysShipping() bool {
	switch r {
	case ReturnReasonDefective, ReturnReasonWrongItem, ReturnReasonNotAsDescribed:
		return true
	case ReturnReasonChangeOfMind, ReturnReasonOther:
		return false
	}
	return false
}

func (r ReturnReasonCode) Rejectable() bool { return r.Valid() && !r.SellerPaysShipping() }

func (r *ReturnRequest) AddEvidence(e AfterSaleEvidence) {
	if e.Role == EvidenceReturnLabel {
		r.Label = &e
		return
	}
	r.Evidence = append(r.Evidence, e)
}

func (s ReturnStatus) Open() bool {
	switch s {
	case ReturnRequested, ReturnApproved, ReturnShippedBack:
		return true
	case ReturnReceived, ReturnRejected, ReturnWithdrawn, ReturnLapsed:
		return false
	}
	return false
}

func (s NotReceivedStatus) Open() bool { return s == NotReceivedReported }

func MinimumReturnRefund(refundable int64) int64 { return refundable - refundable/2 }

type AfterSale struct {
	ID          ids.AfterSaleCaseID
	OrderID     ids.OrderID
	OrderNo     string
	Type        AfterSaleType
	CreatedAt   time.Time
	Return      *ReturnRequest
	NotReceived *NotReceivedReport
}

func (a AfterSale) NextDueAt() *time.Time {
	switch {
	case a.Return != nil:
		switch a.Return.Status {
		case ReturnRequested:
			return &a.Return.RespondDueAt
		case ReturnApproved:
			return a.Return.ShipBackDueAt
		case ReturnShippedBack:
			return a.Return.ConfirmDueAt
		case ReturnReceived, ReturnRejected, ReturnWithdrawn, ReturnLapsed:
			return nil
		}
	case a.NotReceived != nil && a.NotReceived.Status.Open():
		return &a.NotReceived.RespondDueAt
	}
	return nil
}

func (a AfterSale) Open() bool {
	return (a.Return != nil && a.Return.Status.Open()) || (a.NotReceived != nil && a.NotReceived.Status.Open())
}

func (s AfterSales) Entries(orderID ids.OrderID, orderNo string) []AfterSale {
	out := make([]AfterSale, 0, len(s.ReturnRequests)+len(s.NotReceivedReports))
	for i := range s.ReturnRequests {
		r := &s.ReturnRequests[i]
		out = append(out, AfterSale{ID: ids.CaseOfReturnRequest(r.ID), OrderID: orderID, OrderNo: orderNo, Type: AfterSaleReturn, CreatedAt: r.RequestedAt, Return: r})
	}
	for i := range s.NotReceivedReports {
		n := &s.NotReceivedReports[i]
		out = append(out, AfterSale{ID: ids.CaseOfNotReceivedReport(n.ID), OrderID: orderID, OrderNo: orderNo, Type: AfterSaleNotReceived, CreatedAt: n.ReportedAt, NotReceived: n})
	}
	slices.SortStableFunc(out, func(a, b AfterSale) int { return a.CreatedAt.Compare(b.CreatedAt) })
	return out
}

func (s AfterSales) Current(orderID ids.OrderID, orderNo string) (AfterSale, bool) {
	entries := s.Entries(orderID, orderNo)
	if len(entries) == 0 {
		return AfterSale{}, false
	}
	if i := slices.IndexFunc(entries, AfterSale.Open); i >= 0 {
		return entries[i], true
	}
	return entries[len(entries)-1], true
}

type AfterSaleFacts struct {
	AfterSaleID uuid.UUID
	OrderID     ids.OrderID
	OrderNo     string
	BuyerID     ids.BuyerID
	StoreID     ids.StoreID
	Currency    string
	Amount      int64
	Reason      string
	DueAt       *time.Time
	At          time.Time
	Auto        bool
}

type ReturnRequestOpened struct{ AfterSaleFacts }

type ReturnRequestApproved struct {
	AfterSaleFacts
	HasReturnLabel bool
}

type ReturnRequestRejected struct{ AfterSaleFacts }

type ReturnShipped struct{ AfterSaleFacts }

type ReturnReceiptConfirmed struct {
	AfterSaleFacts
	ShippedBack bool
}

type ReturnRequestLapsed struct{ AfterSaleFacts }

type NotReceivedOpened struct{ AfterSaleFacts }

type NotReceivedReportApproved struct{ AfterSaleFacts }

type NotReceivedReportRejected struct{ AfterSaleFacts }

type AfterSaleWithdrawn struct {
	AfterSaleFacts
	Type AfterSaleType
}

type SellerRefundIssued struct {
	AfterSaleFacts
	Actor *delegatedactor.Actor
}

type ReturnConfirmationDelayed struct{ AfterSaleFacts }

type RefundBasisKind string

const (
	RefundBasisReturn       RefundBasisKind = "return"
	RefundBasisNotReceived  RefundBasisKind = "notreceived"
	RefundBasisSellerRefund RefundBasisKind = "sellerrefund"
)

func ReturnRefundKey(returnID ids.ReturnRequestID) string {
	return refundKey(RefundBasisReturn, returnID.UUID())
}

func NotReceivedRefundKey(notReceivedReportID ids.NotReceivedReportID) string {
	return refundKey(RefundBasisNotReceived, notReceivedReportID.UUID())
}

func SellerRefundKey(refundID ids.SellerRefundID) string {
	return refundKey(RefundBasisSellerRefund, refundID.UUID())
}

func refundKey(kind RefundBasisKind, id uuid.UUID) string { return string(kind) + ":" + id.String() }

func ParseRefundBasis(requestKey string) (RefundBasisKind, uuid.UUID, bool) {
	prefix, raw, found := strings.Cut(requestKey, ":")
	kind := RefundBasisKind(prefix)
	switch kind {
	case RefundBasisReturn, RefundBasisNotReceived, RefundBasisSellerRefund:
	default:
		return "", uuid.Nil(), false
	}
	id, err := uuid.Parse(raw)
	if !found || err != nil {
		return "", uuid.Nil(), false
	}
	return kind, id, true
}
