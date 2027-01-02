package ordering

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/filebody"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
)

const (
	adminEvidencePath  = "/api/files/admin/ordering/after_sale_evidence/"
	EvidenceRoute      = "GET " + afterSaleEvidencePath + "{evidence}"
	AdminEvidenceRoute = "GET " + adminEvidencePath + "{evidence}"
)

var errEvidenceHidden = errors.New("httpapi/ordering: evidence is not visible to this account")

type EvidenceModule interface {
	EvidenceAsset(ctx context.Context, evidenceID ids.AfterSaleEvidenceID) (ids.AssetID, ids.BuyerID, ids.StoreID, error)
	ReadEvidence(ctx context.Context, assetID ids.AssetID) (io.ReadCloser, string, error)
	StoreEvidenceHidden(ctx context.Context, evidenceID ids.AfterSaleEvidenceID) (bool, error)
}

type EvidenceFiles struct {
	m      EvidenceModule
	caller rpc.Caller
	log    *slog.Logger
}

func NewEvidenceFiles(m EvidenceModule, caller rpc.Caller, log *slog.Logger) *EvidenceFiles {
	required.Deps("ordering.NewEvidenceFiles", map[string]bool{"Logger": log == nil})
	return &EvidenceFiles{m: m, caller: caller, log: log}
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
	id, err := ids.Parse[ids.AfterSaleEvidenceID](r.PathValue("evidence"))
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	assetID, err := h.visibleAsset(r.Context(), id)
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
	return &AdminEvidenceFiles{files: *NewEvidenceFiles(m, rpc.Caller{}, log)}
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
	id, err := ids.Parse[ids.AfterSaleEvidenceID](r.PathValue("evidence"))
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

func (h *EvidenceFiles) serve(w http.ResponseWriter, r *http.Request, assetID ids.AssetID) {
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
	filebody.Send(w, r, h.log, body)
}

func (h *EvidenceFiles) visibleAsset(ctx context.Context, evidenceID ids.AfterSaleEvidenceID) (ids.AssetID, error) {
	assetID, buyerID, storeID, err := h.m.EvidenceAsset(ctx, evidenceID)
	if err != nil {
		return ids.AssetID{}, err
	}
	current, err := h.caller.Buyer(ctx)
	if err != nil {
		return ids.AssetID{}, err
	}
	if current == buyerID {
		return assetID, nil
	}
	st, ok, err := h.caller.OptionalStore(ctx)
	if err != nil {
		return ids.AssetID{}, err
	}
	if !ok || st.StoreID != storeID {
		return ids.AssetID{}, errEvidenceHidden
	}
	hidden, err := h.m.StoreEvidenceHidden(ctx, evidenceID)
	if err != nil {
		return ids.AssetID{}, err
	}
	if hidden {
		return ids.AssetID{}, errEvidenceHidden
	}
	return assetID, nil
}

func (h *EvidenceFiles) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, errEvidenceHidden), apperr.KindOf(err) == apperr.KindNotFound, apperr.KindOf(err) == apperr.KindPermissionDenied:
		http.Error(w, "not found", http.StatusNotFound)
	default:
		rpc.RecordFrom(r.Context()).Fail(err)
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}
