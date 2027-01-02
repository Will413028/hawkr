package moderation

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"net/http"
	"net/http/httptest"

	"connectrpc.com/connect"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/measurepb"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type imageModule struct {
	in    moderation.ReadSnapshotImageInput
	err   error
	calls int
}

func (m *imageModule) ReadSnapshotImage(_ context.Context, in moderation.ReadSnapshotImageInput) (moderation.FileContent, error) {
	m.in, m.calls = in, m.calls+1
	if m.err != nil {
		return moderation.FileContent{}, m.err
	}
	return moderation.FileContent{Body: io.NopCloser(strings.NewReader("PNG")), ContentType: "image/png"}, nil
}

func serveImage(m *imageModule, ctx context.Context, path string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	mux.Handle(EvidenceImageRoute, NewAdminEvidenceImage(m, slog.New(slog.DiscardHandler)))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil))
	return rec
}

func TestEvidenceImageEndpointAuthorizesAdminsAndMapsErrors(t *testing.T) {
	snapshot, asset := uuid.NewV7(), ids.New[ids.AssetID](uuid.NewV7)
	path := "/api/files/admin/moderation/evidence_snapshots/" + snapshot.String() + "/images/" + asset.String()
	customer := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(5)})
	for name, c := range map[string]struct {
		ctx  context.Context
		want int
	}{"visitor": {context.Background(), 401}, "customer": {customer, 403}} {
		m := &imageModule{}
		if rec := serveImage(m, c.ctx, path); rec.Code != c.want || m.calls != 0 {
			t.Fatalf("%s: code=%d calls=%d", name, rec.Code, m.calls)
		}
	}
	m := &imageModule{}
	rec := serveImage(m, adminCtx(idfixture.Admin(42)), path)
	if rec.Code != 200 || rec.Body.String() != "PNG" || rec.Header().Get("Content-Type") != "image/png" || rec.Header().Get("Cache-Control") != "private, no-store" ||
		m.in != (moderation.ReadSnapshotImageInput{AdminID: idfixture.Admin(42), SnapshotID: snapshot, AssetID: asset}) {
		t.Fatalf("read: code=%d in=%+v", rec.Code, m.in)
	}
	for _, bad := range []string{
		"/api/files/admin/moderation/evidence_snapshots/x/images/" + asset.String(),
		"/api/files/admin/moderation/evidence_snapshots/" + snapshot.String() + "/images/x",
	} {
		m := &imageModule{}
		if rec := serveImage(m, adminCtx(idfixture.Admin(42)), bad); rec.Code != 404 || m.calls != 0 {
			t.Fatalf("%s: code=%d calls=%d", bad, rec.Code, m.calls)
		}
	}
	for name, c := range map[string]struct {
		err  error
		code int
	}{
		"pending": {apperr.DeveloperOnly(apperr.KindUnavailable, "pending"), 503},
		"missing": {moderation.ErrFileMissing, 404},
		"broken":  {errors.New("secret"), 500},
	} {
		if rec := serveImage(&imageModule{err: c.err}, adminCtx(idfixture.Admin(42)), path); rec.Code != c.code || strings.Contains(rec.Body.String(), "secret") {
			t.Fatalf("%s: code=%d body=%q", name, rec.Code, rec.Body.String())
		}
	}
}

func TestGetCaseGivesEveryReportedImageItsViewURI(t *testing.T) {
	id := uuid.NewV7()
	assets := []ids.AssetID{ids.New[ids.AssetID](uuid.NewV7), ids.New[ids.AssetID](uuid.NewV7)}
	uri := func(asset ids.AssetID) string {
		return "/api/files/admin/moderation/evidence_snapshots/" + id.String() + "/images/" + asset.String()
	}
	for name, tc := range map[string]struct {
		owner   string
		readers EvidenceOwners
		uris    func(*adminpb.ReportedContentSnapshot) []string
	}{
		"chat and context": {
			owner: "IM",
			readers: EvidenceOwners{IM: imEvidenceFake{id: {ID: id, AuthorKind: "STORE", AuthorID: idfixture.Store(4).UUID(), Content: im.EvidenceContent{
				Images: []im.EvidenceImage{{SecureAssetID: assets[0]}}, Seq: 2, Context: []im.EvidenceContext{{Seq: 1, Images: []im.EvidenceImage{{SecureAssetID: assets[1]}}, SentAt: time.Now()}},
			}}}},
			uris: func(s *adminpb.ReportedContentSnapshot) []string {
				return []string{s.GetChat().GetImages()[0].GetViewUri(), s.GetChat().GetContext()[0].GetImages()[0].GetViewUri()}
			},
		},
		"buyer avatar": {
			owner:   "BUYER",
			readers: EvidenceOwners{Buyer: buyerEvidenceFake{id: {ID: id, Content: buyer.EvidenceContent{Avatar: &buyer.EvidenceAvatar{SecureAssetID: assets[0]}}}}},
			uris: func(s *adminpb.ReportedContentSnapshot) []string {
				return []string{s.GetBuyer().GetAvatar().GetViewUri()}
			},
		},
		"store logo and cover": {
			owner:   "SELLER",
			readers: EvidenceOwners{Seller: sellerImageFake{ID: id, Content: seller.EvidenceContent{Logo: &seller.EvidenceImage{SecureAssetID: assets[0]}, Cover: &seller.EvidenceImage{SecureAssetID: assets[1]}}}},
			uris: func(s *adminpb.ReportedContentSnapshot) []string {
				return []string{s.GetStore().GetLogo().GetViewUri(), s.GetStore().GetCover().GetViewUri()}
			},
		},
	} {
		f := &fakeCases{detail: moderation.CaseDetail{Case: moderation.Case{ID: ids.New[ids.CaseID](uuid.NewV7), Version: 1, OpenedAt: time.Now()}, Snapshots: []moderation.CaseSnapshot{{OwnerKind: tc.owner, SnapshotID: id}}}}
		resp, err := newAdminEnv(t, f, tc.readers).GetCase(t.Context(), connect.NewRequest(&adminpb.GetCaseRequest{Id: uuid.NewV7().String()}))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := tc.uris(resp.Msg.GetSnapshots()[0])
		for i, value := range got {
			if value != uri(assets[i]) {
				t.Errorf("%s: view_uri = %q, want %q", name, value, uri(assets[i]))
			}
		}
	}
}

type sellerImageFake seller.EvidenceSnapshot

func (f sellerImageFake) EvidenceSnapshotsByIDs(context.Context, []uuid.UUID) ([]seller.EvidenceSnapshot, error) {
	return []seller.EvidenceSnapshot{seller.EvidenceSnapshot(f)}, nil
}

type snapshotLinks struct {
	measurepb.ContentSource
	found map[uuid.UUID]measurepb.Evidence
	asked *[]contentkind.EvidenceSnapshotRef
}

func (f snapshotLinks) SnapshotEvidence(_ context.Context, refs []contentkind.EvidenceSnapshotRef) (map[uuid.UUID]measurepb.Evidence, error) {
	*f.asked = append(*f.asked, refs...)
	return f.found, nil
}

func TestGetMatchReviewCarriesTheContentAndEntrySnapshotsSeparately(t *testing.T) {
	content := contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerSocial, SnapshotID: uuid.NewV7()}
	entry := contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerSocial, SnapshotID: uuid.NewV7()}
	var asked []contentkind.EvidenceSnapshotRef
	found := map[uuid.UUID]measurepb.Evidence{}
	for ref, value := range map[uuid.UUID]string{content.SnapshotID: "/content", entry.SnapshotID: "/entry"} {
		e := measurepb.Evidence{}
		e.Images = append(e.Images, evidenceImageWithURI(value))
		found[ref] = e
	}
	h := &Admin{
		sanctions: &governanceModule{matchReview: moderation.MatchReview{ID: ids.New[ids.MatchReviewID](uuid.NewV7), EvidenceRef: &content, EntryEvidenceRef: &entry}},
		links:     snapshotLinks{found: found, asked: &asked},
	}
	got, err := h.GetMatchReview(context.Background(), connect.NewRequest(&adminpb.GetMatchReviewRequest{Id: uuid.NewV7().String()}))
	if err != nil {
		t.Fatal(err)
	}
	review := got.Msg.GetReview()
	if review.GetContentSnapshot().GetSnapshotId() != content.SnapshotID.String() || review.GetContentSnapshot().GetImages()[0].GetViewUri() != "/content" ||
		review.GetEntrySnapshot().GetSnapshotId() != entry.SnapshotID.String() || review.GetEntrySnapshot().GetImages()[0].GetViewUri() != "/entry" {
		t.Fatalf("match review snapshots = %v", review)
	}
	if !slices.Equal(asked, []contentkind.EvidenceSnapshotRef{content, entry}) {
		t.Fatalf("asked = %v", asked)
	}
	delete(found, entry.SnapshotID)
	got, err = h.GetMatchReview(context.Background(), connect.NewRequest(&adminpb.GetMatchReviewRequest{Id: uuid.NewV7().String()}))
	if err != nil || got.Msg.GetReview().GetEntrySnapshot() != nil || got.Msg.GetReview().GetContentSnapshot() == nil {
		t.Fatalf("cleared entry snapshot: %v err=%v", got.Msg.GetReview(), err)
	}
}

func TestResolveMatchReviewDoesNotReadSnapshotsAfterCommitting(t *testing.T) {
	ref := contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerSocial, SnapshotID: uuid.NewV7()}
	var asked []contentkind.EvidenceSnapshotRef
	h := &Admin{
		sanctions: &governanceModule{resolveMatchResult: moderation.ResolveMatchReviewResult{Review: moderation.MatchReview{ID: ids.New[ids.MatchReviewID](uuid.NewV7), EvidenceRef: &ref, EntryEvidenceRef: &ref}}},
		links:     snapshotLinks{asked: &asked},
	}
	ctx := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(77)})
	_, err := h.ResolveMatchReview(ctx, connect.NewRequest(&adminpb.ResolveMatchReviewRequest{Id: uuid.NewV7().String(), Etag: rpc.Etag(1)}))
	if err != nil || len(asked) != 0 {
		t.Fatalf("snapshots asked after commit = %v err=%v", asked, err)
	}
}

func evidenceImageWithURI(uri string) *adminpb.EvidenceImage {
	return &adminpb.EvidenceImage{ViewUri: uri}
}
