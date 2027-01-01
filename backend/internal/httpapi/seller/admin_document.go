package seller

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/adminfile"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
)

const DocumentRoute = "GET /api/files/admin/seller/kyc_applications/{application_id}/documents/{position}"

func documentURI(applicationID uuid.UUID, position int) string {
	return "/api/files/admin/seller/kyc_applications/" + applicationID.String() + "/documents/" + strconv.Itoa(position)
}

type DocumentModule interface {
	ReadKYCDocument(context.Context, model.ReadKYCDocumentInput) (model.FileContent, error)
}

type AdminDocuments struct {
	m   DocumentModule
	log *slog.Logger
}

func NewAdminDocuments(m DocumentModule, log *slog.Logger) *AdminDocuments {
	required.Deps("seller.NewAdminDocuments", map[string]bool{"Logger": log == nil})
	return &AdminDocuments{m: m, log: log}
}

func (h *AdminDocuments) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	adminID, ok := adminfile.Require(w, r)
	if !ok {
		return
	}
	in, found := documentRequest(r)
	if !found {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	in.AdminID = adminID
	content, err := h.m.ReadKYCDocument(r.Context(), in)
	if err != nil {
		adminfile.Failure(w, r, h.log, err, "KYC 證件")
		return
	}
	adminfile.Write(w, r, h.log, adminfile.Content(content))
}

func documentRequest(r *http.Request) (model.ReadKYCDocumentInput, bool) {
	id, err := uuid.Parse(r.PathValue("application_id"))
	if err != nil {
		return model.ReadKYCDocumentInput{}, false
	}
	position, err := strconv.Atoi(r.PathValue("position"))
	if err != nil || position < 0 {
		return model.ReadKYCDocumentInput{}, false
	}
	return model.ReadKYCDocumentInput{ApplicationID: id, Position: position}, true
}
