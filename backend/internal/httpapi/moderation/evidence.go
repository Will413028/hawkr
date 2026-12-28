package moderation

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/adminfile"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
)

const (
	EvidenceReportRoute  = "GET /api/files/admin/moderation/reports/{report_id}/submissions/{seq}/evidence/{position}"
	EvidenceRequestRoute = "GET /api/files/admin/moderation/measure_requests/{request_id}/evidence/{position}"
	EvidenceInquiryRoute = "GET /api/files/admin/moderation/case_inquiries/{inquiry_id}/evidence/{position}"
)

type EvidenceModule interface {
	ReadEvidence(context.Context, moderation.ReadEvidenceInput) (model.FileContent, error)
}

type AdminEvidence struct {
	m       EvidenceModule
	kind    moderation.EvidenceKind
	idParam string
	log     *slog.Logger
}

func NewAdminEvidence(m EvidenceModule, kind moderation.EvidenceKind, log *slog.Logger) *AdminEvidence {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	idParam := "report_id"
	switch kind {
	case moderation.EvidenceReport:
	case moderation.EvidenceRequest:
		idParam = "request_id"
	case moderation.EvidenceInquiry:
		idParam = "inquiry_id"
	}
	return &AdminEvidence{m: m, kind: kind, idParam: idParam, log: log}
}

func (h *AdminEvidence) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	adminID, ok := adminfile.Require(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(r.PathValue(h.idParam))
	position, perr := strconv.Atoi(r.PathValue("position"))
	if err != nil || perr != nil || position < 0 {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	seq := 0
	if h.kind == moderation.EvidenceReport {
		if seq, err = strconv.Atoi(r.PathValue("seq")); err != nil || seq < 0 {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
	}
	content, err := h.m.ReadEvidence(r.Context(), moderation.ReadEvidenceInput{AdminID: adminID, Kind: h.kind, RefID: id, SubmissionSeq: seq, Position: position})
	if err != nil {
		adminfile.Failure(w, r, h.log, err, "治理佐證")
		return
	}
	adminfile.Write(w, r, h.log, content)
}
