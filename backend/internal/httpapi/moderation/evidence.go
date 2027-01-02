package moderation

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/adminfile"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
)

const (
	EvidenceReportRoute  = "GET /api/files/admin/moderation/reports/{report_id}/submissions/{seq}/evidence/{position}"
	EvidenceRequestRoute = "GET /api/files/admin/moderation/measure_requests/{request_id}/evidence/{position}"
	EvidenceInquiryRoute = "GET /api/files/admin/moderation/case_inquiries/{inquiry_id}/evidence/{position}"
	EvidenceImageRoute   = "GET /api/files/admin/moderation/evidence_snapshots/{snapshot_id}/images/{asset_id}"
)

type EvidenceModule interface {
	ReadEvidence(context.Context, moderation.ReadEvidenceInput) (moderation.FileContent, error)
}

type AdminEvidence struct {
	m       EvidenceModule
	kind    moderation.EvidenceKind
	idParam string
	log     *slog.Logger
}

func NewAdminEvidence(m EvidenceModule, kind moderation.EvidenceKind, log *slog.Logger) *AdminEvidence {
	required.Deps("moderation.NewAdminEvidence", map[string]bool{"Logger": log == nil})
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
	adminfile.Write(w, r, h.log, adminfile.Content(content))
}

type EvidenceImageModule interface {
	ReadSnapshotImage(context.Context, moderation.ReadSnapshotImageInput) (moderation.FileContent, error)
}

type AdminEvidenceImage struct {
	m   EvidenceImageModule
	log *slog.Logger
}

func NewAdminEvidenceImage(m EvidenceImageModule, log *slog.Logger) *AdminEvidenceImage {
	required.Deps("moderation.NewAdminEvidenceImage", map[string]bool{"Logger": log == nil})
	return &AdminEvidenceImage{m: m, log: log}
}

func (h *AdminEvidenceImage) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	adminID, ok := adminfile.Require(w, r)
	if !ok {
		return
	}
	snapshotID, serr := uuid.Parse(r.PathValue("snapshot_id"))
	assetID, aerr := ids.Parse[ids.AssetID](r.PathValue("asset_id"))
	if serr != nil || aerr != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	content, err := h.m.ReadSnapshotImage(r.Context(), moderation.ReadSnapshotImageInput{AdminID: adminID, SnapshotID: snapshotID, AssetID: assetID})
	if err != nil {
		adminfile.Failure(w, r, h.log, err, "證據圖片")
		return
	}
	adminfile.Write(w, r, h.log, adminfile.Content(content))
}
