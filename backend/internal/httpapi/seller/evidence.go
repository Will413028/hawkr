package seller

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"uuid"

	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
)

const (
	EvidenceReportRoute  = "GET /api/files/admin/seller/reports/{report_id}/evidence/{position}"
	EvidenceRequestRoute = "GET /api/files/admin/seller/measure_requests/{request_id}/evidence/{position}"
	EvidenceInquiryRoute = "GET /api/files/admin/seller/case_inquiries/{inquiry_id}/evidence/{position}"
)

type EvidenceModule interface {
	ReadEvidence(context.Context, model.ReadEvidenceInput) (model.FileContent, error)
}

type AdminEvidence struct {
	m       EvidenceModule
	kind    model.EvidenceKind
	idParam string
	log     *slog.Logger
}

func NewAdminEvidence(m EvidenceModule, kind model.EvidenceKind, log *slog.Logger) *AdminEvidence {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	idParam := "report_id"
	switch kind {
	case model.EvidenceReport:
	case model.EvidenceRequest:
		idParam = "request_id"
	case model.EvidenceInquiry:
		idParam = "inquiry_id"
	}
	return &AdminEvidence{m: m, kind: kind, idParam: idParam, log: log}
}

func (h *AdminEvidence) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	adminID, ok := adminFile(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(r.PathValue(h.idParam))
	position, perr := strconv.Atoi(r.PathValue("position"))
	if err != nil || perr != nil || position < 0 {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	content, err := h.m.ReadEvidence(r.Context(), model.ReadEvidenceInput{AdminID: adminID, Kind: h.kind, RefID: id, Position: position})
	if err != nil {
		fileFailure(w, r, h.log, err, "治理佐證")
		return
	}
	writeFile(w, r, h.log, content)
}
