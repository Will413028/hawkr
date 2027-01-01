package moderation

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type evidenceModule struct {
	in      moderation.ReadEvidenceInput
	content moderation.FileContent
	err     error
	calls   int
}

func (e *evidenceModule) ReadEvidence(_ context.Context, in moderation.ReadEvidenceInput) (moderation.FileContent, error) {
	e.in, e.calls = in, e.calls+1
	return e.content, e.err
}

func serveEvidence(m *evidenceModule, log *slog.Logger, ctx context.Context, path string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	mux.Handle(EvidenceReportRoute, NewAdminEvidence(m, moderation.EvidenceReport, log))
	mux.Handle(EvidenceRequestRoute, NewAdminEvidence(m, moderation.EvidenceRequest, log))
	mux.Handle(EvidenceInquiryRoute, NewAdminEvidence(m, moderation.EvidenceInquiry, log))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil))
	return rec
}

func TestEvidenceEndpointsAuthorizeAdminsAndMapErrorsWithoutLeaking(t *testing.T) {
	report, request := uuid.NewV7(), uuid.NewV7()
	reportPath := "/api/files/admin/moderation/reports/" + report.String() + "/submissions/2/evidence/1"
	appealPath := "/api/files/admin/moderation/measure_requests/" + request.String() + "/evidence/0"
	customer := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(5)})
	for name, c := range map[string]struct {
		ctx  context.Context
		want int
	}{"visitor": {context.Background(), 401}, "customer": {customer, 403}} {
		m := &evidenceModule{}
		if rec := serveEvidence(m, slog.New(slog.DiscardHandler), c.ctx, reportPath); rec.Code != c.want || m.calls != 0 || rec.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("%s：code=%d calls=%d", name, rec.Code, m.calls)
		}
	}
	m := &evidenceModule{content: moderation.FileContent{Body: io.NopCloser(strings.NewReader("PDF")), ContentType: "application/pdf"}}
	rec := serveEvidence(m, slog.New(slog.DiscardHandler), adminCtx(idfixture.Admin(42)), reportPath)
	if rec.Code != 200 || rec.Body.String() != "PDF" || rec.Header().Get("Content-Type") != "application/pdf" || rec.Header().Get("X-Content-Type-Options") != "nosniff" ||
		m.in != (moderation.ReadEvidenceInput{AdminID: idfixture.Admin(42), Kind: moderation.EvidenceReport, RefID: report, SubmissionSeq: 2, Position: 1}) {
		t.Fatalf("report：code=%d in=%+v", rec.Code, m.in)
	}
	if rec := serveEvidence(m, slog.New(slog.DiscardHandler), adminCtx(idfixture.Admin(42)), appealPath); rec.Code != 200 || m.in != (moderation.ReadEvidenceInput{AdminID: idfixture.Admin(42), Kind: moderation.EvidenceRequest, RefID: request, Position: 0}) {
		t.Fatalf("appeal：code=%d in=%+v", rec.Code, m.in)
	}
	for _, bad := range []string{
		"/api/files/admin/moderation/reports/not-a-uuid/submissions/0/evidence/0", "/api/files/admin/moderation/reports/" + report.String() + "/submissions/0/evidence/x",
		"/api/files/admin/moderation/reports/" + report.String() + "/submissions/0/evidence/-1",
		"/api/files/admin/moderation/reports/" + report.String() + "/submissions/-1/evidence/0",
	} {
		m := &evidenceModule{}
		if rec := serveEvidence(m, slog.New(slog.DiscardHandler), adminCtx(idfixture.Admin(42)), bad); rec.Code != 404 || m.calls != 0 {
			t.Fatalf("%s：code=%d calls=%d", bad, rec.Code, m.calls)
		}
	}
	for name, c := range map[string]struct {
		err        error
		code       int
		retryAfter bool
		level      string
	}{
		"missing in media": {fmt.Errorf("x：%w", moderation.ErrFileMissing), 404, false, "ERROR"},
		"not secure":       {fmt.Errorf("x：%w", media.ErrNotSecure), 404, false, "ERROR"},
		"not found":        {apperr.DeveloperOnly(apperr.KindNotFound, "evidence not found"), 404, false, ""},
		"media down":       {errors.New("secret internal detail"), 500, false, "ERROR"},
	} {
		var logs strings.Builder
		record := &rpc.RequestRecord{}
		rec := serveEvidence(&evidenceModule{err: c.err}, slog.New(slog.NewTextHandler(&logs, nil)), rpc.WithRequestRecord(adminCtx(idfixture.Admin(42)), record), appealPath)
		if rec.Code != c.code || (rec.Header().Get("Retry-After") != "") != c.retryAfter || strings.Contains(rec.Body.String(), "secret") {
			t.Fatalf("%s：code=%d retry-after=%q body=%q", name, rec.Code, rec.Header().Get("Retry-After"), rec.Body.String())
		}
		if c.level == "" && logs.Len() != 0 || c.level != "" && !strings.Contains(logs.String(), "level="+c.level) && (rec.Code < 500 || record.Outcome().Err == nil) {
			t.Fatalf("%s：log=%q，要 %q", name, logs.String(), c.level)
		}
	}
}
