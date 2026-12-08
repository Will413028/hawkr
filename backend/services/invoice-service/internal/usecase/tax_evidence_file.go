package usecase

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	"github.com/Will413028/hawkr/go-pkg/middleware/grpc/interceptor"
	"go.uber.org/zap"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	"github.com/Will413028/hawkr/invoice-service/internal/client/media"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

type TaxEvidenceReader interface {
	ReadTaxEvidence(ctx context.Context, objectKey string, taxProfileID int64) (data []byte, contentType, filename string, err error)
}

type TaxEvidenceFile struct {
	issuers  domain.IssuerRepository
	profiles domain.SellerTaxProfileRepository
	audit    domain.AuditRepository
	media    TaxEvidenceReader
	now      func() time.Time
	log      *zap.Logger
}

const auditResourceTaxEvidence = "INVOICE_TAX_EVIDENCE"

type TaxEvidenceContent struct {
	Data        []byte
	ContentType string
	FileName    string
}

func NewTaxEvidenceFile(
	issuers domain.IssuerRepository,
	profiles domain.SellerTaxProfileRepository,
	audit domain.AuditRepository,
	media TaxEvidenceReader,
	log *zap.Logger,
) *TaxEvidenceFile {
	return &TaxEvidenceFile{issuers: issuers, profiles: profiles, audit: audit, media: media, now: time.Now, log: log}
}

func (u *TaxEvidenceFile) Read(ctx context.Context, actorAccountID, storeID, documentID int64) (TaxEvidenceContent, error) {
	if actorAccountID <= 0 || storeID <= 0 || documentID <= 0 {
		return TaxEvidenceContent{}, errDocumentNotFound()
	}

	issuer, err := u.issuers.GetByRef(ctx, codemeta.InvoiceIssuerTypeSeller.Value, storeID)
	if err != nil {
		return TaxEvidenceContent{}, taxEvidenceLookupError(err)
	}
	profile, err := u.profiles.GetByIssuer(ctx, issuer.ID)
	if err != nil {
		return TaxEvidenceContent{}, taxEvidenceLookupError(err)
	}

	keys := profile.EvidenceKeys()
	if documentID > int64(len(keys)) {
		return TaxEvidenceContent{}, errDocumentNotFound()
	}
	objectKey := keys[documentID-1]
	if objectKey == "" {
		return TaxEvidenceContent{}, errDocumentNotFound()
	}

	if err := u.recordAccess(ctx, actorAccountID, profile.ID, documentID, objectKey); err != nil {
		return TaxEvidenceContent{}, err
	}

	data, contentType, fileName, err := u.media.ReadTaxEvidence(ctx, objectKey, profile.ID)
	if err != nil {
		if errors.Is(err, media.ErrAssetNotFound) {
			return TaxEvidenceContent{}, errDocumentNotFound()
		}
		u.log.Error("invoice.tax_evidence.media_read_failed",
			zap.Int64("store_id", storeID),
			zap.Int64("document_id", documentID),
			zap.Error(err))
		return TaxEvidenceContent{}, fmt.Errorf("invoice: read tax evidence: %w", err)
	}
	if len(data) == 0 {
		return TaxEvidenceContent{}, errDocumentNotFound()
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	if fileName == "" {
		fileName = "tax-evidence-" + strconv.FormatInt(documentID, 10)
	}
	return TaxEvidenceContent{Data: data, ContentType: contentType, FileName: fileName}, nil
}

func taxEvidenceLookupError(err error) error {
	if isBizCode(err, bizcode.InvoiceProviderAccountNotFound) || isBizCode(err, bizcode.SellerTaxProfileNotFound) {
		return errDocumentNotFound()
	}
	return err
}

func (u *TaxEvidenceFile) recordAccess(ctx context.Context, actor, profileID, position int64, objectKey string) error {
	corr := interceptor.CorrelationIDFromContext(ctx)
	var corrPtr *string
	if corr != "" {
		corrPtr = &corr
	}
	if _, err := u.audit.AppendAdminAuditLog(ctx, domain.NewAdminAuditLogEntry{
		ActorAccountID: actor,
		Action:         auditActionPIIReveal,
		ResourceType:   auditResourceTaxEvidence,
		ResourceID:     profileID,
		ReasonCode:     auditReasonRead,
		ReasonDetail: fmt.Sprintf("ADM 讀取稅籍佐證檔（plan 8f-1）：position=%d object_key=%s",
			position, objectKey),
		CorrelationID: corrPtr,
		Now:           u.now(),
	}); err != nil {
		u.log.Error("invoice.tax_evidence.audit.failed",
			zap.Int64("profile_id", profileID), zap.Int64("position", position), zap.Error(err))
		return fmt.Errorf("invoice: record tax evidence access: %w", err)
	}
	observeAdminPIIReveal()
	return nil
}
