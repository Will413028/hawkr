package media

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"connectrpc.com/connect"

	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/media/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/media/v1/mediav1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

const (
	delegatedSessionRef = "0196a2b0-0000-7000-8000-000000000009"
)

var (
	delegatedAdminID = idfixture.Admin(41)
	delegatedStoreID = idfixture.Store(5)
)

type fakeSessions struct {
	sessions map[string]moddelegation.DelegationSession
	denied   []moddelegation.DelegatedMethod
	touched  []ids.DelegationSessionID
}

func (f *fakeSessions) TouchDelegation(_ context.Context, id ids.DelegationSessionID) error {
	f.touched = append(f.touched, id)
	return nil
}

func (f *fakeSessions) OwnDelegationSession(_ context.Context, id ids.DelegationSessionID, _ ids.AdminID) (moddelegation.DelegationSession, error) {
	v, ok := f.sessions[id.String()]
	if !ok {
		return moddelegation.DelegationSession{}, apperr.DeveloperOnly(apperr.KindNotFound, "delegation session not found")
	}
	return v, nil
}

func (f *fakeSessions) AuthorizeDelegated(_ context.Context, c moddelegation.DelegatedCaller) error {
	if c.Session.Status != moddelegation.DelegationActive {
		f.denied = append(f.denied, c.Method)
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "delegation session revoked or timed out")
	}
	if !slices.Contains(c.Session.Capabilities, c.Method.Capability) {
		f.denied = append(f.denied, c.Method)
		return apperr.DeveloperOnly(apperr.KindPermissionDenied, "session lacks the capability")
	}
	return nil
}

type fakeRunner struct {
	reads int
	err   error
}

func (f *fakeRunner) BeginDelegatedRead(_ context.Context, c moddelegation.DelegatedCaller, _ string) (moddelegation.DelegatedReadTicket, seller.Store, error) {
	f.reads++
	if f.err != nil {
		return moddelegation.DelegatedReadTicket{}, seller.Store{}, f.err
	}
	return moddelegation.DelegatedReadTicket{}, seller.Store{StoreID: c.Session.Target.StoreID}, nil
}

func (f *fakeRunner) CompleteDelegatedRead(context.Context, moddelegation.DelegatedReadTicket) error {
	return nil
}

func (f *fakeRunner) FailDelegatedRead(context.Context, moddelegation.DelegatedReadTicket, error) error {
	return nil
}

type fakeBegin struct {
	who  media.Uploader
	size int64
	err  error

	in    media.BeginInput
	token string
	state media.UploadStatus
}

func (f *fakeBegin) BeginUpload(_ context.Context, u media.Uploader, in media.BeginInput) (media.BeginResult, error) {
	f.who, f.in = u, in
	if f.err != nil {
		return media.BeginResult{}, f.err
	}
	return media.BeginResult{Token: "pub", URL: "https://store.example/put", Headers: map[string]string{"Content-MD5": in.MD5}, ExpiresAt: time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)}, nil
}

func (f *fakeBegin) CompleteUpload(_ context.Context, u media.Uploader, token string) error {
	f.who, f.token = u, token
	return f.err
}

func (f *fakeBegin) GetUpload(_ context.Context, u media.Uploader, token string) (media.UploadStatus, error) {
	f.who, f.token = u, token
	return f.state, f.err
}

func (f *fakeBegin) BeginSecureUpload(_ context.Context, u media.Uploader, size int64) (media.SecureBeginResult, error) {
	f.who, f.size = u, size
	if f.err != nil {
		return media.SecureBeginResult{}, f.err
	}
	return media.SecureBeginResult{Token: "tok", ChunkSize: media.SecureChunkSize, ChunkCount: 3, ExpiresAt: time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)}, nil
}

type delegatedEnv struct {
	sessions *fakeSessions
	runner   *fakeRunner
	begin    *fakeBegin
	client   mediav1connect.MediaAppServiceClient
}

func newDelegatedEnv(t *testing.T, caps ...moddelegation.Capability) *delegatedEnv {
	t.Helper()
	s := &fakeSessions{sessions: map[string]moddelegation.DelegationSession{
		delegatedSessionRef: {ID: ids.MustParse[ids.DelegationSessionID](delegatedSessionRef), Status: moddelegation.DelegationActive, Capabilities: caps,
			Actor: moddelegation.DelegationActor{AdminID: delegatedAdminID}, Target: moddelegation.DelegationTarget{StoreID: delegatedStoreID}},
	}}
	r, b := &fakeRunner{}, &fakeBegin{}
	in, err := httpdelegation.NewInterceptor(s, slog.New(slog.DiscardHandler), DelegatedDeclaration)
	if err != nil {
		t.Fatal(err)
	}
	h := newApp(b, rpc.Caller{}, r, slog.New(slog.DiscardHandler))
	path, handler := mediav1connect.NewMediaAppServiceHandler(h, connect.WithInterceptors(rpc.NewInterceptor(slog.New(slog.DiscardHandler), DelegatedDeclaration.Procedures()...), rpc.NewAccessInterceptor(testAccess), in))
	mux := http.NewServeMux()
	mux.Handle(path, handler)
	srv := httptest.NewServer(withAdmin(mux, delegatedAdminID))
	t.Cleanup(srv.Close)
	return &delegatedEnv{sessions: s, runner: r, begin: b, client: mediav1connect.NewMediaAppServiceClient(srv.Client(), srv.URL)}
}

func withAdmin(next http.Handler, adminID ids.AdminID) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(httpdelegation.DelegationSessionHeader) != "" {
			r = r.WithContext(rpc.WithPrincipal(r.Context(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: adminID}))
		}
		next.ServeHTTP(w, r)
	})
}

func TestASessionHeaderCannotOpenASecureUpload(t *testing.T) {
	e := newDelegatedEnv(t, moddelegation.CapabilityMediaUpload)
	req := connect.NewRequest(&pb.BeginSecureUploadRequest{Size: 1024})
	req.Header().Set(httpdelegation.DelegationSessionHeader, delegatedSessionRef)
	if _, err := e.client.BeginSecureUpload(context.Background(), req); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("err = %v，預期 permission_denied", err)
	}
	if e.begin.size != 0 || e.runner.reads != 0 || len(e.sessions.denied) != 0 {
		t.Fatalf("不可代行的方法不該到元件或授權：size=%d reads=%d denied=%+v", e.begin.size, e.runner.reads, e.sessions.denied)
	}
}

func withCred[T any](m *T, c *connect.Request[T]) *connect.Request[T] {
	c.Header().Set(httpdelegation.DelegationSessionHeader, delegatedSessionRef)
	return c
}

func TestDelegatedPublicUploadUploaderIsTheAdminOnTheStore(t *testing.T) {
	e := newDelegatedEnv(t, moddelegation.CapabilityMediaUpload)
	want := media.Uploader{AdminID: delegatedAdminID, Store: delegatedStoreID}
	ctx := context.Background()

	bres, err := e.client.BeginUpload(ctx, withCred(nil, connect.NewRequest(&pb.BeginUploadRequest{Size: 10, ContentType: "image/png", Md5: "AAAAAAAAAAAAAAAAAAAAAA=="})))
	if err != nil {
		t.Fatal(err)
	}
	if e.begin.who != want || e.begin.in.Size != 10 || e.begin.in.ContentType != "image/png" || e.begin.in.MD5 != "AAAAAAAAAAAAAAAAAAAAAA==" {
		t.Fatalf("BeginUpload：uploader=%+v in=%+v", e.begin.who, e.begin.in)
	}
	if bres.Msg.GetStagedToken() != "pub" || bres.Msg.GetUploadUrl() != "https://store.example/put" || bres.Msg.GetUploadHeaders()["Content-MD5"] == "" || bres.Msg.GetExpireTime() == nil {
		t.Fatalf("回應 = %v", bres.Msg)
	}

	e.begin.who = media.Uploader{}
	if _, err := e.client.CompleteUpload(ctx, withCred(nil, connect.NewRequest(&pb.CompleteUploadRequest{StagedToken: "t1"}))); err != nil {
		t.Fatal(err)
	}
	if e.begin.who != want || e.begin.token != "t1" {
		t.Fatalf("CompleteUpload：uploader=%+v token=%q", e.begin.who, e.begin.token)
	}

	e.begin.who = media.Uploader{}
	e.begin.state = media.UploadStatus{State: "REJECTED", RejectReason: "SIZE_MISMATCH", ExpiresAt: time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)}
	gres, err := e.client.GetUpload(ctx, withCred(nil, connect.NewRequest(&pb.GetUploadRequest{StagedToken: "t2"})))
	if err != nil {
		t.Fatal(err)
	}
	if e.begin.who != want || e.begin.token != "t2" {
		t.Fatalf("GetUpload：uploader=%+v token=%q", e.begin.who, e.begin.token)
	}
	if gres.Msg.GetState() != pb.UploadState_UPLOAD_STATE_REJECTED || gres.Msg.RejectReason == nil || gres.Msg.GetRejectReason() != pb.RejectReason_REJECT_REASON_SIZE_MISMATCH || gres.Msg.GetExpireTime() == nil {
		t.Fatalf("回應 = %v", gres.Msg)
	}
	if len(e.sessions.denied) != 0 {
		t.Fatalf("放行的請求不該被拒絕：%+v", e.sessions.denied)
	}
}

func TestDelegatedPublicUploadWithoutTheCapabilityIsDenied(t *testing.T) {
	e := newDelegatedEnv(t, moddelegation.CapabilityPostsWrite)
	ctx := context.Background()
	calls := map[string]func() error{
		"BeginUpload": func() error {
			_, err := e.client.BeginUpload(ctx, withCred(nil, connect.NewRequest(&pb.BeginUploadRequest{Size: 1})))
			return err
		},
		"CompleteUpload": func() error {
			_, err := e.client.CompleteUpload(ctx, withCred(nil, connect.NewRequest(&pb.CompleteUploadRequest{StagedToken: "t"})))
			return err
		},
		"GetUpload": func() error {
			_, err := e.client.GetUpload(ctx, withCred(nil, connect.NewRequest(&pb.GetUploadRequest{StagedToken: "t"})))
			return err
		},
	}
	for name, call := range calls {
		if connect.CodeOf(call()) != connect.CodePermissionDenied {
			t.Errorf("%s 缺能力要 permission_denied", name)
		}
	}
	if e.runner.reads != 0 || e.begin.token != "" || e.begin.in.Size != 0 {
		t.Fatalf("被拒絕的請求不該進模組：%+v", e.begin)
	}
}

func TestDelegatedPublicUploadWithoutCredentialIsUnauthenticated(t *testing.T) {
	e := newDelegatedEnv(t, moddelegation.CapabilityMediaUpload)
	_, err := e.client.GetUpload(context.Background(), connect.NewRequest(&pb.GetUploadRequest{StagedToken: "t"}))
	if connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("err = %v", err)
	}
}

func TestDelegatedPublicUploadModuleErrorsPassThrough(t *testing.T) {
	e := newDelegatedEnv(t, moddelegation.CapabilityMediaUpload)
	e.begin.err = apperr.DeveloperOnly(apperr.KindNotFound, "staged upload not found")
	_, err := e.client.CompleteUpload(context.Background(), withCred(nil, connect.NewRequest(&pb.CompleteUploadRequest{StagedToken: "x"})))
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("err = %v", err)
	}
}
