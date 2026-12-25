package ordering

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

const (
	adminEvidencePath  = "/api/files/admin/ordering/after_sale_evidence/"
	EvidenceRoute      = "GET " + afterSaleEvidencePath + "{evidence}"
	AdminEvidenceRoute = "GET " + adminEvidencePath + "{evidence}"
)

var errEvidenceHidden = errors.New("httpapi/ordering: evidence is not visible to this account")

type EvidenceModule interface {
	EvidenceAsset(ctx context.Context, evidenceID uuid.UUID) (uuid.UUID, int64, int64, error)
	ReadEvidence(ctx context.Context, assetID uuid.UUID) (io.ReadCloser, string, error)
	StoreEvidenceHidden(ctx context.Context, evidenceID uuid.UUID) (bool, error)
}

type EvidenceFiles struct {
	m      EvidenceModule
	buyers rpc.BuyerLookup
	stores ActingStores
	log    *slog.Logger
}

func NewEvidenceFiles(m EvidenceModule, buyers rpc.BuyerLookup, stores ActingStores, log *slog.Logger) *EvidenceFiles {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &EvidenceFiles{m: m, buyers: buyers, stores: stores, log: log}
}

func (h *EvidenceFiles) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	p, ok := rpc.PrincipalFrom(r.Context())
	switch {
	case !ok:
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	case p.Kind != identity.PrincipalAccount:
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	id, err := uuid.Parse(r.PathValue("evidence"))
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	assetID, err := h.visibleAsset(r.Context(), p.ID, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.serve(w, r, assetID)
}

type AdminEvidenceFiles struct {
	files EvidenceFiles
}

func NewAdminEvidenceFiles(m EvidenceModule, log *slog.Logger) *AdminEvidenceFiles {
	return &AdminEvidenceFiles{files: *NewEvidenceFiles(m, nil, nil, log)}
}

func (h *AdminEvidenceFiles) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	p, ok := rpc.PrincipalFrom(r.Context())
	switch {
	case !ok:
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	case p.Kind != identity.PrincipalAdmin:
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	id, err := uuid.Parse(r.PathValue("evidence"))
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	assetID, _, _, err := h.files.m.EvidenceAsset(r.Context(), id)
	if err != nil {
		h.files.fail(w, r, err)
		return
	}
	h.files.serve(w, r, assetID)
}

func (h *EvidenceFiles) serve(w http.ResponseWriter, r *http.Request, assetID uuid.UUID) {
	body, contentType, err := h.m.ReadEvidence(r.Context(), assetID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	defer func() { _ = body.Close() }()
	w.Header().Set("Content-Type", contentType)
	if !strings.HasPrefix(contentType, "image/") {
		w.Header().Set("Content-Disposition", `attachment; filename="after-sale-document.pdf"`)
	}
	if _, err := io.Copy(w, body); err != nil {
		h.log.WarnContext(r.Context(), "httpapi.after_sale_evidence_write_failed", "error", err)
	}
}

func (h *EvidenceFiles) visibleAsset(ctx context.Context, accountID int64, evidenceID uuid.UUID) (uuid.UUID, error) {
	assetID, buyerID, storeID, err := h.m.EvidenceAsset(ctx, evidenceID)
	if err != nil {
		return uuid.UUID{}, err
	}
	current, err := h.buyers.CurrentBuyerID(ctx, accountID)
	if err == nil && current == buyerID {
		return assetID, nil
	}
	if err != nil && apperr.KindOf(err) != apperr.KindNotFound {
		return uuid.UUID{}, err
	}
	st, err := h.stores.ActingStore(ctx, accountID, seller.CapOrderFulfill)
	if err != nil {
		return uuid.UUID{}, err
	}
	if st.StoreID != storeID {
		return uuid.UUID{}, errEvidenceHidden
	}
	hidden, err := h.m.StoreEvidenceHidden(ctx, evidenceID)
	if err != nil {
		return uuid.UUID{}, err
	}
	if hidden {
		return uuid.UUID{}, errEvidenceHidden
	}
	return assetID, nil
}

func (h *EvidenceFiles) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, errEvidenceHidden), apperr.KindOf(err) == apperr.KindNotFound, apperr.KindOf(err) == apperr.KindPermissionDenied:
		http.Error(w, "not found", http.StatusNotFound)
	default:
		h.log.ErrorContext(r.Context(), "httpapi.after_sale_evidence_read_failed", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}
