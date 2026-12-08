package usecase

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	pkgerrors "github.com/Will413028/hawkr/go-pkg/errors"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	"github.com/Will413028/hawkr/go-pkg/pagination"
	"github.com/Will413028/hawkr/go-pkg/timeutil"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

const (
	listDefaultPageSize int32 = 20

	ListMaxPageSize int32 = 100
)

var ErrInvalidDate = errors.New("invoice: date must be YYYY-MM-DD")

func ParseInvoiceDateRange(from, to string) (domain.DateRange, error) {
	var out domain.DateRange
	if from != "" {
		t, err := parseTaipeiDay(from)
		if err != nil {
			return domain.DateRange{}, err
		}
		utc := t.UTC()
		out.From = &utc
	}
	if to != "" {
		t, err := parseTaipeiDay(to)
		if err != nil {
			return domain.DateRange{}, err
		}
		end := t.Add(24*time.Hour - time.Second).UTC()
		out.To = &end
	}
	return out, nil
}

func parseTaipeiDay(s string) (time.Time, error) {
	t, err := time.ParseInLocation("2006-01-02", s, timeutil.LocationTaipei)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: %q", ErrInvalidDate, s)
	}
	return t, nil
}

func pageOf(page, pageSize int32) (domain.Page, int32, int32) {
	normPage, normSize, offset := pagination.NormalizePage(page, pageSize, listDefaultPageSize, ListMaxPageSize)
	return domain.Page{Limit: normSize, Offset: offset}, normPage, normSize
}

type DocumentListItem struct {
	Document domain.Document

	LatestOperationID int64

	IssuerRefID int64

	RecipientNote string
}

type DocumentListPage struct {
	Records  []DocumentListItem
	Total    int32
	Page     int32
	PageSize int32
}

type TimelineItem struct {
	OccurredAt time.Time
	Event      string
	Note       string
}

type DocumentDetailView struct {
	Document       domain.Document
	Issuer         domain.Issuer
	Lines          []domain.DocumentLine
	Timeline       []TimelineItem
	CarrierSummary string

	CarrierType       string
	LatestOperationID int64
}

type ComplaintPage struct {
	Records  []ComplaintView
	Total    int32
	Page     int32
	PageSize int32
}

type AdminComplaintPage struct {
	Records  []AdminComplaintView
	Total    int32
	Page     int32
	PageSize int32
}

type AdminComplaintView struct {
	Complaint              ComplaintView
	StoreID                int64
	ViolationCountInWindow int64
}

type JobPage struct {
	Records  []domain.OperationView
	Total    int32
	Page     int32
	PageSize int32
}

type BuyerDocumentsInput struct {
	BuyerID      int64
	Dates        domain.DateRange
	Status       string
	DocumentKind string
	Page         int32
	PageSize     int32
}

func (u *Query) ListBuyerDocuments(ctx context.Context, in BuyerDocumentsInput) (DocumentListPage, error) {
	page, normPage, normSize := pageOf(in.Page, in.PageSize)
	q := domain.BuyerDocumentQuery{
		BuyerID:      in.BuyerID,
		Dates:        in.Dates,
		Status:       in.Status,
		DocumentKind: in.DocumentKind,
		Page:         page,
	}
	rows, err := u.documents.ListForBuyer(ctx, q)
	if err != nil {
		return DocumentListPage{}, err
	}
	total, err := u.documents.CountForBuyer(ctx, q)
	if err != nil {
		return DocumentListPage{}, err
	}
	out := DocumentListPage{Records: make([]DocumentListItem, 0, len(rows)), Total: clampCount(total), Page: normPage, PageSize: normSize}
	for _, d := range rows {
		out.Records = append(out.Records, DocumentListItem{Document: d})
	}
	return out, nil
}

func (u *Query) GetBuyerDocument(ctx context.Context, buyerID, documentID int64) (DocumentDetailView, error) {
	doc, err := u.documents.GetForBuyerByID(ctx, documentID, buyerID)
	if err != nil {
		return DocumentDetailView{}, err
	}
	return u.documentDetail(ctx, doc, buyerCarrierView)
}

func (u *Query) GetBuyerOrderDocument(ctx context.Context, buyerID int64, orderNo string, documentID int64) (DocumentDetailView, error) {
	doc, err := u.documents.GetForBuyerByID(ctx, documentID, buyerID)
	if err != nil {
		return DocumentDetailView{}, err
	}
	if orderNo != "" && !documentBelongsToOrder(doc, orderNo) {
		return DocumentDetailView{}, documentNotFound()
	}
	return u.documentDetail(ctx, doc, buyerCarrierView)
}

func documentBelongsToOrder(doc domain.Document, orderNo string) bool {
	return doc.SourceType == sourceTypeOrder && derefString(doc.SourceRef) == orderNo
}

func documentNotFound() error {
	return pkgerrors.NewBusiness(bizcode.InvoiceDocumentNotFound, bizcode.Message(bizcode.InvoiceDocumentNotFound))
}

type carrierView int

const (
	buyerCarrierView carrierView = iota
	sellerCarrierView
)

func (u *Query) documentDetail(ctx context.Context, doc domain.Document, view carrierView) (DocumentDetailView, error) {
	out := DocumentDetailView{Document: doc}

	issuer, err := u.issuers.GetByID(ctx, doc.IssuerID)
	if err != nil {
		return DocumentDetailView{}, err
	}
	out.Issuer = issuer

	if out.Lines, err = u.documents.ListLines(ctx, doc.ID); err != nil {
		return DocumentDetailView{}, err
	}
	if out.Timeline, err = u.documentTimeline(ctx, doc.ID); err != nil {
		return DocumentDetailView{}, err
	}

	carrier := ""
	if doc.CarrierId1Ciphertext != nil {
		if err := u.documents.WithDecryptedRecipient(ctx, doc.ID, func(s domain.RecipientSecrets) error {
			switch view {
			case buyerCarrierView:
				carrier = s.CarrierID1
			case sellerCarrierView:
				carrier = MaskCarrierID(derefString(doc.CarrierType), s.CarrierID1)
			}
			return nil
		}); err != nil {
			return DocumentDetailView{}, err
		}
	}
	out.CarrierSummary, out.CarrierType = carrierPresentationOf(
		doc.DocumentKind, derefString(doc.CarrierType), carrier, doc.RecipientTaxID)
	return out, nil
}

func carrierPresentationOf(documentKind, amegoCarrierType, carrier, recipientTaxID string) (summary, carrierType string) {
	if documentKind == codemeta.InvoiceDocumentKindReceipt.Value {
		return "", ""
	}
	if carrier != "" {
		ct := ""
		if kind, ok := domain.CarrierTypeFromAmego(amegoCarrierType); ok {
			ct = kind.Value
		}
		return carrier, ct
	}
	if recipientTaxID == domain.B2CBuyerIdentifier {
		return "", ""
	}
	return recipientTaxID, ""
}

func (u *Query) documentTimeline(ctx context.Context, documentID int64) ([]TimelineItem, error) {
	out := make([]TimelineItem, 0, 8)

	docHistory, err := u.audit.ListStatusHistory(ctx, subjectDocument, documentID)
	if err != nil {
		return nil, err
	}
	for _, h := range docHistory {
		if ev, ok := timelineEventOf(subjectDocument, h.ToStatus); ok {
			out = append(out, TimelineItem{OccurredAt: h.OccurredAt, Event: ev, Note: derefString(h.ReasonDetail)})
		}
	}

	adjustments, err := u.adjustments.ListByDocument(ctx, documentID)
	if err != nil {
		return nil, err
	}
	for _, adj := range adjustments {
		if adj.AdjustmentType != adjustmentTypeAllowance || adj.Status != adjustmentStatusCompleted {
			continue
		}
		history, err := u.audit.ListStatusHistory(ctx, subjectAdjustment, adj.ID)
		if err != nil {
			return nil, err
		}
		for _, h := range history {
			if h.ToStatus != adjustmentStatusCompleted {
				continue
			}
			out = append(out, TimelineItem{
				OccurredAt: h.OccurredAt,
				Event:      codemeta.InvoiceDocumentTimelineEventAllowanceApplied.Value,
				Note:       derefString(h.ReasonDetail),
			})
		}
	}

	sort.SliceStable(out, func(i, j int) bool { return out[i].OccurredAt.Before(out[j].OccurredAt) })
	return out, nil
}

const subjectAdjustment = "ADJUSTMENT"

const complaintOpenDelay = 24 * time.Hour

const orderComplaintScanLimit int32 = 20

type OrderInvoiceView struct {
	OrderNo string

	Mode        string
	State       string
	StateNotice string

	Documents []DocumentSummaryView

	SnapshotVersion     int32
	NotifiedEmailMasked string

	CanRequestCorrection bool
	CanFileComplaint     bool
	ComplaintOpensAt     *time.Time
	ExistingComplaintID  int64

	LatestCorrectionID int64
}

type DocumentSummaryView struct {
	Document       domain.Document
	CarrierSummary string

	CarrierType string
}

func (u *Query) GetOrderInvoice(ctx context.Context, buyerID int64, orderNo string) (OrderInvoiceView, error) {
	docs, err := u.documents.ListOrderDocumentsForBuyer(ctx, orderNo, buyerID)
	if err != nil {
		return OrderInvoiceView{}, err
	}

	out := OrderInvoiceView{OrderNo: orderNo, Documents: make([]DocumentSummaryView, 0, len(docs))}
	if len(docs) == 0 {
		cancelled, err := u.cancelledOrders.IsCancelledForBuyer(ctx, orderNo, buyerID)
		if err != nil {
			return OrderInvoiceView{}, err
		}
		state := orderInvoiceStateAwaitingPayment
		if cancelled {
			state = orderInvoiceStateOrderCancelled
		}
		out.State = state
		out.StateNotice = StateNoticeFor("", state)
		return out, nil
	}

	latest := docs[0]
	out.Mode = latest.FulfillmentMode
	out.SnapshotVersion = latest.SnapshotVersion

	for _, d := range docs {
		carrier, err := u.revealCarrier(ctx, d, buyerCarrierView)
		if err != nil {
			return OrderInvoiceView{}, err
		}
		summary, carrierType := carrierPresentationOf(
			d.DocumentKind, derefString(d.CarrierType), carrier, d.RecipientTaxID)
		out.Documents = append(out.Documents, DocumentSummaryView{
			Document:       d,
			CarrierSummary: summary,
			CarrierType:    carrierType,
		})
	}

	hasAllowance, err := u.hasCompletedAllowance(ctx, latest.ID)
	if err != nil {
		return OrderInvoiceView{}, err
	}
	out.State = projectOrderInvoiceState(latest, hasAllowance)
	out.StateNotice = StateNoticeFor(latest.DocumentKind, out.State)

	if latest.RecipientEmailCiphertext != nil {
		if err := u.documents.WithDecryptedRecipient(ctx, latest.ID, func(s domain.RecipientSecrets) error {
			out.NotifiedEmailMasked = MaskEmail(s.Email)
			return nil
		}); err != nil {
			return OrderInvoiceView{}, err
		}
	}

	out.CanRequestCorrection, err = u.canRequestCorrection(ctx, latest, hasAllowance)
	if err != nil {
		return OrderInvoiceView{}, err
	}

	opensAt := complaintOpensAt(docs)
	out.ComplaintOpensAt = &opensAt

	existing, err := u.openComplaintOfOrder(ctx, buyerID, orderNo)
	if err != nil {
		return OrderInvoiceView{}, err
	}
	out.ExistingComplaintID = existing
	out.CanFileComplaint = existing == 0 && !u.now().Before(opensAt)

	if corr, err := u.corrections.GetLatestByOrder(ctx, orderNo, buyerID); err == nil {
		out.LatestCorrectionID = corr.ID
	} else if !pkgerrors.IsCode(err, bizcode.InvoiceCorrectionNotAllowed) {
		return OrderInvoiceView{}, err
	}
	return out, nil
}

func (u *Query) revealCarrier(ctx context.Context, doc domain.Document, view carrierView) (string, error) {
	if doc.CarrierId1Ciphertext == nil {
		return "", nil
	}
	var out string
	err := u.documents.WithDecryptedRecipient(ctx, doc.ID, func(s domain.RecipientSecrets) error {
		switch view {
		case buyerCarrierView:
			out = s.CarrierID1
		case sellerCarrierView:
			out = MaskCarrierID(derefString(doc.CarrierType), s.CarrierID1)
		}
		return nil
	})
	return out, err
}

func (u *Query) hasCompletedAllowance(ctx context.Context, documentID int64) (bool, error) {
	adjustments, err := u.adjustments.ListByDocument(ctx, documentID)
	if err != nil {
		return false, err
	}
	for _, adj := range adjustments {
		if adj.AdjustmentType == adjustmentTypeAllowance && adj.Status == adjustmentStatusCompleted {
			return true, nil
		}
	}
	return false, nil
}

func projectOrderInvoiceState(doc domain.Document, hasAllowance bool) string {
	if hasAllowance && doc.Status == codemeta.InvoiceDocumentStatusIssued.Value {
		return orderInvoiceStateAllowanceApplied
	}
	if state, ok := documentStatusToBuyerState[doc.Status]; ok {
		return state
	}
	return orderInvoiceStateProcessing
}

func (u *Query) canRequestCorrection(ctx context.Context, doc domain.Document, hasAllowance bool) (bool, error) {
	if doc.DocumentKind == codemeta.InvoiceDocumentKindReceipt.Value {
		return false, nil
	}
	switch doc.Status {
	case codemeta.InvoiceDocumentStatusPending.Value:
		ops, err := u.operations.ListByDocument(ctx, doc.ID)
		if err != nil {
			return false, err
		}
		for _, op := range ops {
			if op.Status == codemeta.InvoiceOperationStatusAwaitingTrigger.Value ||
				op.Status == codemeta.InvoiceOperationStatusReady.Value {
				return true, nil
			}
		}
		return false, nil
	case codemeta.InvoiceDocumentStatusIssued.Value:
		if hasAllowance || doc.TaxPeriodCode == nil {
			return false, nil
		}
		now := u.now()
		within, err := domain.WithinVoidWindow(*doc.TaxPeriodCode, now)
		if err != nil {
			u.logger().Warn("invoice.query.void_window.undecidable")
			return false, nil
		}
		if !within {
			return false, nil
		}
		reported, err := domain.ReportedStatus(*doc.TaxPeriodCode, now)
		if err != nil {
			u.logger().Warn("invoice.query.reported_status.undecidable")
			return false, nil
		}
		return reported == domain.ReportedStatusNotReported, nil
	default:
		return false, nil
	}
}

func (u *Query) openComplaintOfOrder(ctx context.Context, buyerID int64, orderNo string) (int64, error) {
	c, found, err := findOpenComplaint(ctx, u.complaints, buyerID, orderNo)
	if err != nil || !found {
		return 0, err
	}
	return c.ID, nil
}

func (u *Query) GetBuyerCorrection(ctx context.Context, buyerID int64, orderNo string, correctionID int64) (domain.CorrectionRequest, error) {
	return u.corrections.GetForBuyer(ctx, correctionID, buyerID, orderNo)
}

func (u *Query) ListBuyerOrderComplaints(ctx context.Context, buyerID int64, orderNo string, page, pageSize int32) (ComplaintPage, error) {
	sqlPage, normPage, normSize := pageOf(page, pageSize)
	q := domain.BuyerComplaintQuery{BuyerID: buyerID, OrderNo: orderNo, Page: sqlPage}
	rows, err := u.complaints.ListForBuyerOrder(ctx, q)
	if err != nil {
		return ComplaintPage{}, err
	}
	total, err := u.complaints.CountForBuyerOrder(ctx, q)
	if err != nil {
		return ComplaintPage{}, err
	}
	views, err := u.complaintViews(ctx, rows)
	if err != nil {
		return ComplaintPage{}, err
	}
	return ComplaintPage{Records: views, Total: clampCount(total), Page: normPage, PageSize: normSize}, nil
}

func (u *Query) complaintViews(ctx context.Context, rows []domain.Complaint) ([]ComplaintView, error) {
	now := u.now()
	from, to := now, now
	for _, c := range rows {
		from = minTime(from, c.SlaDueAt)
		to = maxTime(to, c.SlaDueAt)
	}
	cal, err := loadBusinessCalendar(ctx, u.businessDay, from, to)
	if err != nil {
		return nil, err
	}

	out := make([]ComplaintView, 0, len(rows))
	kinds := make(map[int64]string, len(rows))
	for _, c := range rows {
		events, err := u.complaints.ListEvents(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		v := viewWith(c, events, cal, now)
		v.ExpectedDocKind = u.expectedDocKind(ctx, c.DocumentID, kinds)
		out = append(out, v)
	}
	return out, nil
}

type SellerDocumentsInput struct {
	StoreID      int64
	Dates        domain.DateRange
	Mode         string
	Status       string
	OrderNo      string
	AbnormalOnly bool
	Page         int32
	PageSize     int32
}

func (u *Query) ListSellerDocuments(ctx context.Context, in SellerDocumentsInput) (DocumentListPage, error) {
	page, normPage, normSize := pageOf(in.Page, in.PageSize)
	q := domain.SellerDocumentQuery{
		StoreID:          in.StoreID,
		Dates:            in.Dates,
		Mode:             in.Mode,
		Status:           in.Status,
		OrderNo:          in.OrderNo,
		AbnormalOnly:     in.AbnormalOnly,
		AbnormalStatuses: abnormalDocumentStatuses,
		Page:             page,
	}
	rows, err := u.documents.ListForSeller(ctx, q)
	if err != nil {
		return DocumentListPage{}, err
	}
	total, err := u.documents.CountForSeller(ctx, q)
	if err != nil {
		return DocumentListPage{}, err
	}
	out := DocumentListPage{Records: make([]DocumentListItem, 0, len(rows)), Total: clampCount(total), Page: normPage, PageSize: normSize}
	for _, row := range rows {
		out.Records = append(out.Records, DocumentListItem{
			Document:          row.Document,
			LatestOperationID: row.LatestOperationID,
		})
	}
	return out, nil
}

type SellerDocumentDetailView struct {
	Detail DocumentDetailView

	NextResendAvailableAt *time.Time
}

func (u *Query) GetSellerDocument(ctx context.Context, storeID, documentID int64) (SellerDocumentDetailView, error) {
	item, err := u.documents.GetForSeller(ctx, documentID, storeID)
	if err != nil {
		return SellerDocumentDetailView{}, err
	}
	detail, err := u.documentDetail(ctx, item.Document, sellerCarrierView)
	if err != nil {
		return SellerDocumentDetailView{}, err
	}
	detail.LatestOperationID = item.LatestOperationID
	return SellerDocumentDetailView{
		Detail:                detail,
		NextResendAvailableAt: NextResendAvailableAt(item.Document, u.now()),
	}, nil
}

func (u *Query) GetSellerJob(ctx context.Context, storeID, jobID int64) (domain.OperationView, error) {
	return u.operations.GetViewForSeller(ctx, jobID, storeID)
}

var externalIssuanceStatuses = []string{
	codemeta.InvoiceOperationStatusManualProcessAllowed.Value,
	codemeta.InvoiceOperationStatusNotApplicable.Value,
	codemeta.InvoiceOperationStatusResolvedExternally.Value,
}

func (u *Query) ListOrderExternalIssuances(ctx context.Context, storeID int64, orderNo string, page, pageSize int32) (JobPage, error) {
	sqlPage, normPage, normSize := pageOf(page, pageSize)
	rows, err := u.operations.ListOrderExternalIssuances(ctx, storeID, orderNo, externalIssuanceStatuses, sqlPage)
	if err != nil {
		return JobPage{}, err
	}
	total, err := u.operations.CountOrderExternalIssuances(ctx, storeID, orderNo, externalIssuanceStatuses)
	if err != nil {
		return JobPage{}, err
	}
	return JobPage{Records: rows, Total: clampCount(total), Page: normPage, PageSize: normSize}, nil
}

type SellerComplaintsInput struct {
	StoreID int64

	View string

	SortByDue bool
	Page      int32
	PageSize  int32
}

var ErrUnknownView = errors.New("invoice: unknown view name")

func (u *Query) ListSellerComplaints(ctx context.Context, in SellerComplaintsInput) (ComplaintPage, error) {
	statuses, err := expandView(sellerComplaintViews, in.View)
	if err != nil {
		return ComplaintPage{}, err
	}
	sqlPage, normPage, normSize := pageOf(in.Page, in.PageSize)
	q := domain.SellerComplaintQuery{
		StoreID:       in.StoreID,
		StatusFilters: statuses,
		SortByDue:     in.SortByDue,
		Page:          sqlPage,
	}
	rows, err := u.complaints.ListForSeller(ctx, q)
	if err != nil {
		return ComplaintPage{}, err
	}
	total, err := u.complaints.CountForSeller(ctx, q)
	if err != nil {
		return ComplaintPage{}, err
	}
	views, err := u.complaintViews(ctx, rows)
	if err != nil {
		return ComplaintPage{}, err
	}
	return ComplaintPage{Records: views, Total: clampCount(total), Page: normPage, PageSize: normSize}, nil
}

func (u *Query) GetSellerComplaint(ctx context.Context, storeID, complaintID int64) (ComplaintView, error) {
	c, err := u.complaints.GetForSeller(ctx, complaintID, storeID)
	if err != nil {
		return ComplaintView{}, err
	}
	return u.complaintView(ctx, c)
}

func expandView[T any](table map[string]T, view string) (T, error) {
	var zero T
	if view == "" {
		return zero, nil
	}
	v, ok := table[view]
	if !ok {
		return zero, fmt.Errorf("%w: %q", ErrUnknownView, view)
	}
	return v, nil
}

type ReceivedDocumentsInput struct {
	StoreID  int64
	Dates    domain.DateRange
	Status   string
	Page     int32
	PageSize int32
}

func (u *Query) ListSellerReceivedDocuments(ctx context.Context, in ReceivedDocumentsInput) (DocumentListPage, error) {
	page, normPage, normSize := pageOf(in.Page, in.PageSize)
	q := domain.ReceivedDocumentQuery{
		StoreID: in.StoreID,
		Dates:   in.Dates,
		Status:  in.Status,
		Page:    page,
	}
	rows, err := u.documents.ListReceivedForSeller(ctx, q)
	if err != nil {
		return DocumentListPage{}, err
	}
	total, err := u.documents.CountReceivedForSeller(ctx, q)
	if err != nil {
		return DocumentListPage{}, err
	}
	out := DocumentListPage{Records: make([]DocumentListItem, 0, len(rows)), Total: clampCount(total), Page: normPage, PageSize: normSize}
	for _, row := range rows {
		out.Records = append(out.Records, DocumentListItem{
			Document:      row.Document,
			RecipientNote: recipientNoteOf(row),
		})
	}
	return out, nil
}

func recipientNoteOf(row domain.ReceivedDocumentItem) string {
	if row.FirstLineDescription == "" {
		return ""
	}
	if row.LineCount > 1 {
		return fmt.Sprintf("%s等 %d 項", row.FirstLineDescription, row.LineCount)
	}
	return row.FirstLineDescription
}

const taxReviewStatusNotStarted = "NOT_STARTED"

const overviewProbeAmount int64 = 1

type SellerCapabilityView struct {
	IssuerID int64

	TaxReviewStatus string
	InvoiceMode     string
	ProviderStatus  string

	DeadlineAt          *time.Time
	ExtensionCount      int32
	CanRequestExtension bool
	SelfIssueEffective  bool
	IntakeLimit         CheckoutIntakeLimit
}

func (v SellerCapabilityView) CanIssueAutomatically() bool {
	return v.InvoiceMode == codemeta.InvoiceFulfillmentModeAmegoAuto.Value
}

type SellerOverviewView struct {
	Capability SellerCapabilityView

	PendingDocumentCount  int64
	OpenComplaintCount    int64
	OverdueComplaintCount int64

	RecentDocuments []DocumentSummaryView
}

const sellerOverviewRecentLimit int32 = 5

func (u *Query) GetSellerCapability(ctx context.Context, storeID int64) (SellerCapabilityView, error) {
	out := SellerCapabilityView{
		TaxReviewStatus: taxReviewStatusNotStarted,
		ProviderStatus:  projectProviderStatus(false, ""),
	}

	issuer, err := u.issuers.GetByRef(ctx, codemeta.InvoiceIssuerTypeSeller.Value, storeID)
	if err != nil {
		if isBizCode(err, bizcode.InvoiceProviderAccountNotFound) {
			out.InvoiceMode = u.resolveOverviewMode(domain.SellerTaxProfile{}, domain.ProviderAccount{})
			return out, nil
		}
		return SellerCapabilityView{}, err
	}
	out.IssuerID = issuer.ID

	profile, err := u.profiles.GetByIssuer(ctx, issuer.ID)
	switch {
	case err == nil:
		out.TaxReviewStatus = profile.ReviewStatus
		out.DeadlineAt = profile.PendingValidUntil
		out.ExtensionCount = int32(profile.ExtensionCount)
		out.CanRequestExtension = CanRequestTaxExtension(profile)
		out.SelfIssueEffective = profile.SelfIssueEffective()
		out.IntakeLimit = intakeLimitOf(profile)
	case isBizCode(err, bizcode.SellerTaxProfileNotFound):
	default:
		return SellerCapabilityView{}, err
	}

	account, err := u.accounts.GetByIssuer(ctx, issuer.ID, providerAMEGO)
	switch {
	case err == nil:
		out.ProviderStatus = projectProviderStatus(true, account.Status)
	case isBizCode(err, bizcode.InvoiceProviderAccountNotFound):
	default:
		return SellerCapabilityView{}, err
	}

	out.InvoiceMode = u.resolveOverviewMode(profile, account)
	return out, nil
}

func (u *Query) resolveOverviewMode(profile domain.SellerTaxProfile, account domain.ProviderAccount) string {
	return domain.ResolveFulfillmentMode(domain.FulfillmentInput{
		TotalActualAmount:   overviewProbeAmount,
		SellerReviewStatus:  profile.ReviewStatus,
		ProviderStatus:      account.Status,
		AutomationCutoverAt: account.AutomationCutoverAt,
		InvoiceDate:         u.now(),
	}).FulfillmentMode
}

func (u *Query) GetSellerInvoiceOverview(ctx context.Context, storeID int64) (SellerOverviewView, error) {
	capability, err := u.GetSellerCapability(ctx, storeID)
	if err != nil {
		return SellerOverviewView{}, err
	}
	out := SellerOverviewView{Capability: capability, RecentDocuments: []DocumentSummaryView{}}
	if capability.IssuerID == 0 {
		return out, nil
	}

	counts, err := u.overview.SellerCounts(ctx, domain.SellerOverviewCountsQuery{
		IssuerID:                 capability.IssuerID,
		PendingDocumentStatuses:  pendingDocumentStatuses,
		OpenComplaintStatuses:    openComplaintStatuses,
		OverdueComplaintStatuses: overdueComplaintStatuses,
		Now:                      u.now(),
	})
	if err != nil {
		return SellerOverviewView{}, err
	}
	out.PendingDocumentCount = counts.PendingDocumentCount
	out.OpenComplaintCount = counts.OpenComplaintCount
	out.OverdueComplaintCount = counts.OverdueComplaintCount

	recent, err := u.documents.ListRecentForIssuer(ctx, capability.IssuerID, sellerOverviewRecentLimit)
	if err != nil {
		return SellerOverviewView{}, err
	}
	for _, d := range recent {
		summary, carrierType := carrierPresentationOf(d.DocumentKind, "", "", d.RecipientTaxID)
		out.RecentDocuments = append(out.RecentDocuments, DocumentSummaryView{
			Document:       d,
			CarrierSummary: summary,
			CarrierType:    carrierType,
		})
	}
	return out, nil
}

type AdminDocumentsInput struct {
	StoreID  *int64
	OrderNo  string
	Status   string
	Mode     string
	Dates    domain.DateRange
	Page     int32
	PageSize int32
}

func (u *Query) ListDocumentsForAdmin(ctx context.Context, in AdminDocumentsInput) (DocumentListPage, error) {
	page, normPage, normSize := pageOf(in.Page, in.PageSize)
	q := domain.AdminDocumentQuery{
		StoreID: in.StoreID,
		OrderNo: in.OrderNo,
		Status:  in.Status,
		Mode:    in.Mode,
		Dates:   in.Dates,
		Page:    page,
	}
	rows, err := u.documents.ListForAdmin(ctx, q)
	if err != nil {
		return DocumentListPage{}, err
	}
	total, err := u.documents.CountForAdmin(ctx, q)
	if err != nil {
		return DocumentListPage{}, err
	}
	out := DocumentListPage{Records: make([]DocumentListItem, 0, len(rows)), Total: clampCount(total), Page: normPage, PageSize: normSize}
	for _, row := range rows {
		item := DocumentListItem{Document: row.Document, LatestOperationID: row.LatestOperationID}
		if row.IssuerType == codemeta.InvoiceIssuerTypeSeller.Value {
			item.IssuerRefID = row.IssuerRefID
		}
		out.Records = append(out.Records, item)
	}
	return out, nil
}

type AdminJobsInput struct {
	Tab           string
	StoreID       *int64
	OrderNo       string
	OperationType string

	UploadStatus string
	ManualReason string
	Page         int32
	PageSize     int32
}

func (u *Query) ListJobsForAdmin(ctx context.Context, in AdminJobsInput) (JobPage, error) {
	statuses, err := expandView(adminJobTabs, in.Tab)
	if err != nil {
		return JobPage{}, err
	}
	upload, err := expandView(uploadStatusProjections, in.UploadStatus)
	if err != nil {
		return JobPage{}, err
	}
	sqlPage, normPage, normSize := pageOf(in.Page, in.PageSize)
	q := domain.AdminOperationQuery{
		StatusFilters:            statuses,
		IncludeManualDocuments:   in.Tab == adminJobNeedsManualTab,
		ManualDocumentStatuses:   manualDocumentStatuses,
		ExcludeResolvedDocuments: in.Tab == adminJobNeedsManualTab,
		ResolvedDocumentStatuses: resolvedDocumentStatuses,
		StoreID:                  in.StoreID,
		OrderNo:                  in.OrderNo,
		OperationType:            in.OperationType,
		HasUploadStatus:          in.UploadStatus != "",
		UploadStatusCodes:        upload.Codes,
		UploadStatusIncludeNull:  upload.IncludeNull,
		ManualReason:             in.ManualReason,
		Page:                     sqlPage,
	}
	rows, err := u.operations.ListViewsForAdmin(ctx, q)
	if err != nil {
		return JobPage{}, err
	}
	total, err := u.operations.CountViewsForAdmin(ctx, q)
	if err != nil {
		return JobPage{}, err
	}
	return JobPage{Records: rows, Total: clampCount(total), Page: normPage, PageSize: normSize}, nil
}

type AdminComplaintsInput struct {
	Tab       string
	StoreID   *int64
	OrderNo   string
	SortByDue bool
	Page      int32
	PageSize  int32
}

const violationWindowDays = 90

func (u *Query) ListComplaintsForAdmin(ctx context.Context, in AdminComplaintsInput) (AdminComplaintPage, error) {
	tab, err := expandView(adminComplaintTabs, in.Tab)
	if err != nil {
		return AdminComplaintPage{}, err
	}
	sqlPage, normPage, normSize := pageOf(in.Page, in.PageSize)
	now := u.now()
	q := domain.AdminComplaintQuery{
		StatusFilters:        tab.Statuses,
		IncludeDueOverdue:    tab.IncludeDueOverdue,
		DueOverdueStatuses:   tab.DueOverdue,
		Now:                  now,
		StoreID:              in.StoreID,
		OrderNo:              in.OrderNo,
		SortByDue:            in.SortByDue,
		ViolationStatus:      violationComplaintStatus,
		ViolationWindowStart: now.AddDate(0, 0, -violationWindowDays),
		Page:                 sqlPage,
	}
	rows, err := u.complaints.ListForAdmin(ctx, q)
	if err != nil {
		return AdminComplaintPage{}, err
	}
	total, err := u.complaints.CountForAdmin(ctx, q)
	if err != nil {
		return AdminComplaintPage{}, err
	}
	plain := make([]domain.Complaint, 0, len(rows))
	for _, row := range rows {
		plain = append(plain, row.Complaint)
	}
	views, err := u.complaintViews(ctx, plain)
	if err != nil {
		return AdminComplaintPage{}, err
	}
	out := AdminComplaintPage{Records: make([]AdminComplaintView, 0, len(rows)), Total: clampCount(total), Page: normPage, PageSize: normSize}
	for i, row := range rows {
		out.Records = append(out.Records, AdminComplaintView{
			Complaint:              views[i],
			StoreID:                row.IssuerRefID,
			ViolationCountInWindow: row.ViolationCountInWindow,
		})
	}
	return out, nil
}

type AdminTaxReviewsInput struct {
	Filter   string
	Keyword  string
	Page     int32
	PageSize int32
}

const nearDeadlineWindow = 7 * 24 * time.Hour

type TaxReviewPage struct {
	Records  []TaxReviewItemView
	Total    int32
	Page     int32
	PageSize int32
}

type TaxReviewItemView struct {
	Item          domain.AdminTaxReviewItem
	RemainingDays *int64
}

func (u *Query) ListTaxReviewsForAdmin(ctx context.Context, in AdminTaxReviewsInput) (TaxReviewPage, error) {
	filter, err := expandView(adminTaxReviewFilters, in.Filter)
	if err != nil {
		return TaxReviewPage{}, err
	}
	sqlPage, normPage, normSize := pageOf(in.Page, in.PageSize)
	q := domain.AdminTaxReviewQuery{
		StatusFilters:         filter.Statuses,
		NearDeadlineOnly:      filter.NearDeadline,
		NearDeadlineBefore:    u.now().Add(nearDeadlineWindow),
		ExtendedOnly:          filter.Extended,
		Keyword:               in.Keyword,
		OpenComplaintStatuses: openComplaintStatuses,
		Page:                  sqlPage,
	}
	rows, err := u.profiles.ListReviewsForAdmin(ctx, q)
	if err != nil {
		return TaxReviewPage{}, err
	}
	total, err := u.profiles.CountReviewsForAdmin(ctx, q)
	if err != nil {
		return TaxReviewPage{}, err
	}
	now := u.now()
	out := TaxReviewPage{Records: make([]TaxReviewItemView, 0, len(rows)), Total: clampCount(total), Page: normPage, PageSize: normSize}
	for _, row := range rows {
		out.Records = append(out.Records, TaxReviewItemView{
			Item:          row,
			RemainingDays: remainingDaysUntil(row.Profile.PendingValidUntil, now),
		})
	}
	return out, nil
}

func remainingDaysUntil(deadline *time.Time, now time.Time) *int64 {
	if deadline == nil || deadline.IsZero() {
		return nil
	}
	days := int64(deadline.Sub(now) / (24 * time.Hour))
	return &days
}

type AdminProviderAccountsInput struct {
	Status   string
	Keyword  string
	Page     int32
	PageSize int32
}

type ProviderAccountPage struct {
	Records  []ProviderAccountListItem
	Total    int32
	Page     int32
	PageSize int32
}

type ProviderAccountListItem struct {
	StoreID int64
	Status  string
	Account *domain.ProviderAccountSummary
}

func (u *Query) ListProviderAccountsForAdmin(ctx context.Context, in AdminProviderAccountsInput) (ProviderAccountPage, error) {
	sqlPage, normPage, normSize := pageOf(in.Page, in.PageSize)
	q := domain.AdminProviderAccountQuery{
		Provider:        providerAMEGO,
		StatusFilter:    in.Status,
		MatchNotStarted: in.Status == codemeta.InvoiceProviderAccountStatusNotStarted.Value,
		Keyword:         in.Keyword,
		Page:            sqlPage,
	}
	rows, err := u.accounts.ListForAdmin(ctx, q)
	if err != nil {
		return ProviderAccountPage{}, err
	}
	total, err := u.accounts.CountForAdmin(ctx, q)
	if err != nil {
		return ProviderAccountPage{}, err
	}
	out := ProviderAccountPage{Records: make([]ProviderAccountListItem, 0, len(rows)), Total: clampCount(total), Page: normPage, PageSize: normSize}
	for _, row := range rows {
		item := ProviderAccountListItem{StoreID: row.Issuer.IssuerRefID, Account: row.Account}
		if row.Account == nil {
			item.Status = projectProviderStatus(false, "")
		} else {
			item.Status = projectProviderStatus(true, row.Account.Status)
		}
		out.Records = append(out.Records, item)
	}
	return out, nil
}

type AdminProviderCutoversInput struct {
	StoreID  int64
	Page     int32
	PageSize int32
}

type ProviderCutoverPage struct {
	Records  []domain.ProviderCutover
	Total    int32
	Page     int32
	PageSize int32
}

func (u *Query) ListProviderCutoversForAdmin(ctx context.Context, in AdminProviderCutoversInput) (ProviderCutoverPage, error) {
	account, err := u.accounts.GetByStoreID(ctx, in.StoreID, providerAMEGO)
	if err != nil {
		return ProviderCutoverPage{}, err
	}
	sqlPage, normPage, normSize := pageOf(in.Page, in.PageSize)
	rows, err := u.cutovers.ListForAdmin(ctx, account.ID, sqlPage)
	if err != nil {
		return ProviderCutoverPage{}, err
	}
	total, err := u.cutovers.CountForAdmin(ctx, account.ID)
	if err != nil {
		return ProviderCutoverPage{}, err
	}
	return ProviderCutoverPage{
		Records:  rows,
		Total:    clampCount(total),
		Page:     normPage,
		PageSize: normSize,
	}, nil
}

type AdminAuditLogsInput struct {
	TargetActorAccountID *int64
	StoreID              *int64
	OrderNo              string
	DocumentID           *int64
	JobID                *int64
	OperationType        string
	Dates                domain.DateRange
	Page                 int32
	PageSize             int32
}

type AuditLogPage struct {
	Records  []domain.AdminAuditLogItem
	Total    int32
	Page     int32
	PageSize int32
}

var auditResourceTypes = domain.AuditResourceTypes{
	TaxProfile:      "TAX_PROFILE",
	ProviderAccount: "PROVIDER_ACCOUNT",
	Job:             "JOB",
	Document:        auditResourceDocument,
	Complaint:       auditResourceComplaint,
}

func (u *Query) ListAuditLogsForAdmin(ctx context.Context, in AdminAuditLogsInput) (AuditLogPage, error) {
	sqlPage, normPage, normSize := pageOf(in.Page, in.PageSize)
	q := domain.AdminAuditLogQuery{
		ResourceTypes:        auditResourceTypes,
		TargetActorAccountID: in.TargetActorAccountID,
		StoreID:              in.StoreID,
		OrderNo:              in.OrderNo,
		DocumentID:           in.DocumentID,
		JobID:                in.JobID,
		OperationType:        in.OperationType,
		Dates:                in.Dates,
		Page:                 sqlPage,
	}
	rows, err := u.audit.ListAdminAuditLogsForAdmin(ctx, q)
	if err != nil {
		return AuditLogPage{}, err
	}
	total, err := u.audit.CountAdminAuditLogsForAdmin(ctx, q)
	if err != nil {
		return AuditLogPage{}, err
	}
	return AuditLogPage{Records: rows, Total: clampCount(total), Page: normPage, PageSize: normSize}, nil
}

type KpiItem struct {
	Key         string
	Value       int64
	Available   bool
	WindowLabel string
	Definition  string
}

type AdminOverviewView struct {
	KPIs         []KpiItem
	PriorityJobs []domain.OperationView
}

const adminPriorityJobLimit int32 = 20

var kpiDefinitions = map[string]struct{ Window, Definition string }{
	"pending_tax_reviews": {"目前", "review_status ∈ {SUBMITTED, UNDER_REVIEW, SUPPLEMENT_REQUIRED, SELF_ISSUE_PENDING} 的賣家數（＝A02 佇列全集）"},
	"near_deadline":       {"未來 7 天", "上述之中 deadlineAt − now ≤ 7 天的賣家數。**它是 pending_tax_reviews 的子集，兩者不可相加**"},
	"provider_errors":     {"目前", "providerStatus ∈ {INVALID_CREDENTIAL, PROVIDER_REJECTED, DEGRADED, CONFIG_ERROR} 的賣家數"},
	"pending_jobs":        {"目前", "A05 PENDING ＋ RETRYING 兩個分頁的 job 數"},
	"needs_manual":        {"目前", "A05 NEEDS_MANUAL 分頁的 job 數（job 狀態七值 OR 該 job 所屬 document 為 AWAITING_MANUAL）"},
	"open_complaints":     {"目前", "status ∈ {OPEN, OVERDUE, SELLER_RESPONDED, ESCALATED_TO_ADM} 的申訴數"},
	"overdue_complaints":  {"目前", "上述之中 status = OVERDUE **或** sla_due_at 已過的件數（兩者 OR：OVERDUE 由掃描寫入，掃描到期之間有一段窗口）"},
	"suspended_sellers":   {"目前", "因發票違規而停權中的賣家數。**權威是 sellers.status（seller-service），本服務不持有** ⇒ 取不到就明說取不到，不回 0"},
}

func (u *Query) GetInvoiceOverviewForAdmin(ctx context.Context) (AdminOverviewView, error) {
	now := u.now()
	counts, err := u.overview.AdminCounts(ctx, domain.AdminOverviewCountsQuery{
		TaxReviewQueueStatuses:   taxReviewQueueStatuses,
		NearDeadlineBefore:       now.Add(nearDeadlineWindow),
		ProviderErrorStatuses:    providerErrorStatuses,
		PendingJobStatuses:       pendingJobStatuses(),
		NeedsManualJobStatuses:   needsManualJobStatuses(),
		ManualDocumentStatuses:   manualDocumentStatuses,
		ResolvedDocumentStatuses: resolvedDocumentStatuses,
		OpenComplaintStatuses:    openComplaintStatuses,
		OverdueComplaintStatuses: overdueComplaintStatuses,
		Now:                      now,
	})
	if err != nil {
		return AdminOverviewView{}, err
	}

	out := AdminOverviewView{KPIs: []KpiItem{
		kpi("pending_tax_reviews", counts.PendingTaxReviewCount),
		kpi("near_deadline", counts.NearDeadlineCount),
		kpi("provider_errors", counts.ProviderErrorCount),
		kpi("pending_jobs", counts.PendingJobCount),
		kpi("needs_manual", counts.NeedsManualCount),
		kpi("open_complaints", counts.OpenComplaintCount),
		kpi("overdue_complaints", counts.OverdueComplaintCount),
		unavailableKpi("suspended_sellers"),
	}}

	jobs, err := u.operations.ListPriorityViewsForAdmin(ctx, domain.PriorityOperationQuery{
		OpenStatuses:             openJobStatuses(),
		ManualDocumentStatuses:   manualDocumentStatuses,
		ResolvedDocumentStatuses: resolvedDocumentStatuses,
		Limit:                    adminPriorityJobLimit,
	})
	if err != nil {
		return AdminOverviewView{}, err
	}
	out.PriorityJobs = jobs
	return out, nil
}

func kpi(key string, value int64) KpiItem {
	meta := kpiDefinitions[key]
	return KpiItem{Key: key, Value: value, Available: true, WindowLabel: meta.Window, Definition: meta.Definition}
}

func unavailableKpi(key string) KpiItem {
	meta := kpiDefinitions[key]
	return KpiItem{Key: key, Available: false, WindowLabel: meta.Window, Definition: meta.Definition}
}

func clampCount(v int64) int32 {
	const maxInt32 = int64(^uint32(0) >> 1)
	if v > maxInt32 {
		return int32(maxInt32)
	}
	if v < 0 {
		return 0
	}
	return int32(v)
}

func containsString(set []string, v string) bool {
	for _, s := range set {
		if s == v {
			return true
		}
	}
	return false
}

func CanRequestTaxExtension(profile domain.SellerTaxProfile) bool {
	return profile.ReviewStatus == codemeta.SellerTaxReviewStatusSelfIssuePending.Value &&
		profile.ExtensionCount == 0
}
