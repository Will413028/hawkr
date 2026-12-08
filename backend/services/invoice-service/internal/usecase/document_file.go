package usecase

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	pkgerrors "github.com/Will413028/hawkr/go-pkg/errors"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	"go.uber.org/zap"

	"github.com/Will413028/hawkr/invoice-service/internal/client/media"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

type FileActorKind int

const (
	FileActorBuyer FileActorKind = iota

	FileActorSeller

	FileActorAdmin
)

type FileRequest struct {
	Actor      FileActorKind
	DocumentID int64

	BuyerID int64
	StoreID int64

	Style string
}

type FileResult struct {
	DocumentID int64
	ObjectKey  string
	FileName   string
	Style      string
}

type SecureAssetReader interface {
	ReadSecure(ctx context.Context, objectKey, refID string) (data []byte, contentType, filename string, err error)
}

type DocumentFile struct {
	documents domain.DocumentRepository
	media     SecureAssetReader
	now       func() time.Time
	log       *zap.Logger
}

func NewDocumentFile(
	documents domain.DocumentRepository,
	media SecureAssetReader,
	log *zap.Logger,
) *DocumentFile {
	return &DocumentFile{documents: documents, media: media, now: time.Now, log: log}
}

var allowedStyles = map[string]struct{}{
	"0": {}, "1": {}, "2": {}, "3": {}, "5": {},
}

func (u *DocumentFile) Resolve(ctx context.Context, req FileRequest) (FileResult, error) {
	doc, err := u.authorize(ctx, req)
	if err != nil {
		return FileResult{}, err
	}

	if doc.PdfObjectKey == nil || *doc.PdfObjectKey == "" {
		return FileResult{}, fileUnavailableError(doc, u.reasonFor(doc))
	}

	style := req.Style
	if style == "" {
		style = strconv.Itoa(downloadStyleFor(doc))
	}
	if _, ok := allowedStyles[style]; !ok {
		return FileResult{}, ErrInvalidFileStyle
	}

	return FileResult{
		DocumentID: doc.ID,
		ObjectKey:  *doc.PdfObjectKey,
		FileName:   fileNameFor(doc),
		Style:      style,
	}, nil
}

func (u *DocumentFile) Read(ctx context.Context, req FileRequest) (FileResult, []byte, string, error) {
	res, err := u.Resolve(ctx, req)
	if err != nil {
		return FileResult{}, nil, "", err
	}
	data, contentType, name, err := u.media.ReadSecure(ctx, res.ObjectKey, strconv.FormatInt(res.DocumentID, 10))
	if err != nil {
		if errors.Is(err, media.ErrAssetNotFound) {
			observeDocumentPDFMissing()
		}
		u.log.Error("invoice.document_file.media_read_failed",
			zap.Int64("document_id", res.DocumentID),
			zap.String("object_key", res.ObjectKey),
			zap.Error(err))
		return FileResult{}, nil, "", fmt.Errorf("invoice: read secure asset: %w", err)
	}
	if contentType == "" {
		contentType = pdfContentType
	}
	if name != "" {
		res.FileName = name
	}
	return res, data, contentType, nil
}

func (u *DocumentFile) authorize(ctx context.Context, req FileRequest) (domain.Document, error) {
	if req.DocumentID == 0 {
		return domain.Document{}, errDocumentNotFound()
	}
	switch req.Actor {
	case FileActorBuyer:
		if req.BuyerID == 0 {
			return domain.Document{}, errDocumentNotFound()
		}
		doc, err := u.documents.GetForBuyerByID(ctx, req.DocumentID, req.BuyerID)
		if err != nil {
			return domain.Document{}, mapToNotFound(err)
		}
		return doc, nil
	case FileActorSeller:
		if req.StoreID == 0 {
			return domain.Document{}, errDocumentNotFound()
		}
		item, err := u.documents.GetForSeller(ctx, req.DocumentID, req.StoreID)
		if err != nil {
			return domain.Document{}, mapToNotFound(err)
		}
		return item.Document, nil
	case FileActorAdmin:
		doc, err := u.documents.GetByID(ctx, req.DocumentID)
		if err != nil {
			return domain.Document{}, mapToNotFound(err)
		}
		return doc, nil
	default:
		return domain.Document{}, errDocumentNotFound()
	}
}

func (u *DocumentFile) reasonFor(doc domain.Document) string {
	return documentFileUnavailableReason(doc, u.now())
}

func fileNameFor(doc domain.Document) string {
	if doc.ProviderInvoiceNo != nil && *doc.ProviderInvoiceNo != "" {
		return "invoice-" + *doc.ProviderInvoiceNo + ".pdf"
	}
	if doc.ReceiptNo != nil && *doc.ReceiptNo != "" {
		return "receipt-" + *doc.ReceiptNo + ".pdf"
	}
	return "invoice-" + strconv.FormatInt(doc.ID, 10) + ".pdf"
}

func fileUnavailableError(doc domain.Document, reason string) error {
	switch reason {
	case FileUnavailableCarrierNotWon:
		return pkgerrors.NewBusiness(bizcode.InvoicePdfUnavailableCarrier,
			"載具發票於中獎前不提供發票檔案下載")
	case FileUnavailableExpired:
		return pkgerrors.NewBusiness(bizcode.InvoicePdfExpired,
			"已超過發票檔案的查詢期限")
	default:
		_ = doc
		return errDocumentNotFound()
	}
}

func errDocumentNotFound() error {
	return pkgerrors.NewBusiness(bizcode.InvoiceDocumentNotFound, "文件不存在")
}

var ErrInvalidFileStyle = errors.New("invoice: download style is outside the whitelist {0,1,2,3,5}")

func mapToNotFound(err error) error {
	if isBizCode(err, bizcode.InvoiceDocumentNotFound) {
		return errDocumentNotFound()
	}
	return err
}
