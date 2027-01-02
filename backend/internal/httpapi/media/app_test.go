package media

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/media/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/media/v1/mediav1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type fakeUploads struct {
	begun    []media.BeginInput
	who      []media.Uploader
	tokens   []string
	beginRes media.BeginResult
	status   media.UploadStatus
	err      error

	secureSizes []int64
	secureRes   media.SecureBeginResult
}

func (f *fakeUploads) BeginUpload(_ context.Context, u media.Uploader, in media.BeginInput) (media.BeginResult, error) {
	f.who, f.begun = append(f.who, u), append(f.begun, in)
	return f.beginRes, f.err
}

func (f *fakeUploads) CompleteUpload(_ context.Context, u media.Uploader, token string) error {
	f.who, f.tokens = append(f.who, u), append(f.tokens, token)
	return f.err
}

func (f *fakeUploads) GetUpload(_ context.Context, u media.Uploader, token string) (media.UploadStatus, error) {
	f.who, f.tokens = append(f.who, u), append(f.tokens, token)
	return f.status, f.err
}

func (f *fakeUploads) BeginSecureUpload(_ context.Context, u media.Uploader, size int64) (media.SecureBeginResult, error) {
	f.who = append(f.who, u)
	f.secureSizes = append(f.secureSizes, size)
	return f.secureRes, f.err
}

type env struct {
	client mediav1connect.MediaAppServiceClient
	url    string
}

func newEnv(t *testing.T, app *App) *env {
	t.Helper()
	path, handler := mediav1connect.NewMediaAppServiceHandler(app, connect.WithInterceptors(rpc.NewInterceptor(slog.New(slog.DiscardHandler)), rpc.NewAccessInterceptor(testAccess)))
	mux := http.NewServeMux()
	mux.Handle(path, http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		switch {
		case req.Header.Get("X-Test-Account") != "":
			req = req.WithContext(rpc.WithPrincipal(req.Context(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(7)}))
		case req.Header.Get("X-Test-Admin") != "":
			req = req.WithContext(rpc.WithPrincipal(req.Context(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(7)}))
		}
		handler.ServeHTTP(rw, req)
	}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &env{url: srv.URL, client: mediav1connect.NewMediaAppServiceClient(srv.Client(), srv.URL)}
}

var testAccess = map[string]rpc.Access{
	mediav1connect.MediaAppServiceBeginUploadProcedure:       {Identities: rpc.CallerAccount},
	mediav1connect.MediaAppServiceCompleteUploadProcedure:    {Identities: rpc.CallerAccount},
	mediav1connect.MediaAppServiceGetUploadProcedure:         {Identities: rpc.CallerAccount},
	mediav1connect.MediaAppServiceBeginSecureUploadProcedure: {Identities: rpc.CallerAccount},
}

func signedIn[T any](msg *T) *connect.Request[T] {
	req := connect.NewRequest(msg)
	req.Header().Set("X-Test-Account", "1")
	return req
}

func asAdmin[T any](msg *T) *connect.Request[T] {
	req := connect.NewRequest(msg)
	req.Header().Set("X-Test-Admin", "1")
	return req
}

const token = "x"

func TestMediaAppRequiresALogin(t *testing.T) {
	f := &fakeUploads{}
	e := newEnv(t, newApp(f, rpc.Caller{}, nil, slog.New(slog.DiscardHandler)))
	methods := pb.File_hawkr_media_v1_media_proto.Services().ByName("MediaAppService").Methods()
	if methods.Len() != 4 {
		t.Fatalf("MediaAppService 有 %d 支方法，預期 4", methods.Len())
	}
	for i := range methods.Len() {
		name := string(methods.Get(i).Name())
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, e.url+"/hawkr.media.v1.MediaAppService/"+name, strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s 未登入回 %d，預期 401", name, resp.StatusCode)
		}
	}
	if len(f.who) != 0 {
		t.Fatalf("未登入不該到模組：%v", f.who)
	}
}

func TestOnlyAnAccountCanCall(t *testing.T) {
	f := &fakeUploads{}
	e := newEnv(t, newApp(f, rpc.Caller{}, nil, slog.New(slog.DiscardHandler)))
	ctx := t.Context()
	_, err1 := e.client.BeginUpload(ctx, asAdmin(&pb.BeginUploadRequest{Size: 1, ContentType: "image/png", Md5: "x"}))
	_, err2 := e.client.CompleteUpload(ctx, asAdmin(&pb.CompleteUploadRequest{StagedToken: token}))
	_, err3 := e.client.GetUpload(ctx, asAdmin(&pb.GetUploadRequest{StagedToken: token}))
	_, err4 := e.client.BeginSecureUpload(ctx, asAdmin(&pb.BeginSecureUploadRequest{Size: 1}))
	for i, err := range []error{err1, err2, err3, err4} {
		if connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Errorf("方法 %d：管理員回 %v，預期 permission_denied", i, err)
		}
	}
	if len(f.who) != 0 {
		t.Fatalf("管理員不該到模組：%v", f.who)
	}
}

func TestBeginUploadPassesTheDeclarationAndReturnsTheSignedUpload(t *testing.T) {
	exp := time.Date(2026, 11, 23, 1, 2, 3, 0, time.UTC)
	f := &fakeUploads{beginRes: media.BeginResult{ID: ids.New[ids.UploadID](uuid.New), Token: "tok", URL: "https://s.example/tmp/a", Headers: map[string]string{"Content-Type": "image/png", "Content-MD5": "m"}, ExpiresAt: exp}}
	e := newEnv(t, newApp(f, rpc.Caller{}, nil, slog.New(slog.DiscardHandler)))
	resp, err := e.client.BeginUpload(t.Context(), signedIn(&pb.BeginUploadRequest{Size: 1234, ContentType: "image/png", Md5: "m"}))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.begun) != 1 || f.begun[0] != (media.BeginInput{Size: 1234, ContentType: "image/png", MD5: "m"}) || f.who[0] != (media.Uploader{AccountID: idfixture.Account(7)}) {
		t.Fatalf("送給模組的輸入：%+v %+v", f.begun, f.who)
	}
	m := resp.Msg
	if m.GetStagedToken() != "tok" || m.GetUploadUrl() != "https://s.example/tmp/a" || m.GetUploadHeaders()["Content-MD5"] != "m" || m.GetUploadHeaders()["Content-Type"] != "image/png" || !m.GetExpireTime().AsTime().Equal(exp) {
		t.Fatalf("回應：%v", m)
	}
}

func TestModuleErrorsAreMapped(t *testing.T) {
	cases := map[string]struct {
		err  error
		code connect.Code
	}{
		"InvalidInput":       {apperr.ForUser(apperr.KindInvalidInput, uitext.TestMessage(uitext.ZhTW, "太大")).On("size"), connect.CodeInvalidArgument},
		"NotFound":           {apperr.ForUser(apperr.KindNotFound, uitext.TestMessage(uitext.ZhTW, "找不到這筆上傳")), connect.CodeNotFound},
		"FailedPrecondition": {apperr.ForUser(apperr.KindFailedPrecondition, uitext.TestMessage(uitext.ZhTW, "這筆上傳已過期")), connect.CodeFailedPrecondition},
	}
	for name, c := range cases {
		e := newEnv(t, newApp(&fakeUploads{err: c.err}, rpc.Caller{}, nil, slog.New(slog.DiscardHandler)))
		ctx := t.Context()
		_, err1 := e.client.BeginUpload(ctx, signedIn(&pb.BeginUploadRequest{Size: 1, ContentType: "image/png", Md5: "m"}))
		_, err2 := e.client.CompleteUpload(ctx, signedIn(&pb.CompleteUploadRequest{StagedToken: token}))
		_, err3 := e.client.GetUpload(ctx, signedIn(&pb.GetUploadRequest{StagedToken: token}))
		for i, err := range []error{err1, err2, err3} {
			if connect.CodeOf(err) != c.code {
				t.Errorf("%s 方法 %d：%v，預期 %v", name, i, err, c.code)
				continue
			}
			var lm bool
			var ce *connect.Error
			_ = errors.As(err, &ce)
			for _, d := range ce.Details() {
				if v, derr := d.Value(); derr == nil {
					_, ok := v.(*errdetails.LocalizedMessage)
					lm = lm || ok
				}
			}
			if !lm {
				t.Errorf("%s 方法 %d：沒有 LocalizedMessage", name, i)
			}
		}
	}
}

func TestExpiredCompleteIsFailedPreconditionNotNotFound(t *testing.T) {
	e := newEnv(t, newApp(&fakeUploads{err: apperr.DeveloperOnly(apperr.KindFailedPrecondition, "upload expired")}, rpc.Caller{}, nil, slog.New(slog.DiscardHandler)))
	_, err := e.client.CompleteUpload(t.Context(), signedIn(&pb.CompleteUploadRequest{StagedToken: token}))
	if connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("過期：%v", err)
	}
}

func TestGetUploadReportsRejectionAsStateAndReasonNotAnError(t *testing.T) {
	exp := time.Date(2026, 11, 23, 1, 2, 3, 0, time.UTC)
	f := &fakeUploads{status: media.UploadStatus{State: media.UploadRejected, RejectReason: media.RejectUnrecognizedFormat, ExpiresAt: exp}}
	e := newEnv(t, newApp(f, rpc.Caller{}, nil, slog.New(slog.DiscardHandler)))
	resp, err := e.client.GetUpload(t.Context(), signedIn(&pb.GetUploadRequest{StagedToken: "tok"}))
	if err != nil {
		t.Fatal(err)
	}
	if resp.Msg.GetState() != pb.UploadState_UPLOAD_STATE_REJECTED || resp.Msg.GetRejectReason() != pb.RejectReason_REJECT_REASON_UNRECOGNIZED_FORMAT || resp.Msg.RejectReason == nil || !resp.Msg.GetExpireTime().AsTime().Equal(exp) || f.tokens[0] != "tok" {
		t.Fatalf("回應：%v", resp.Msg)
	}
	f.status = media.UploadStatus{State: media.UploadReady, ExpiresAt: exp}
	resp, err = e.client.GetUpload(t.Context(), signedIn(&pb.GetUploadRequest{StagedToken: "tok"}))
	if err != nil || resp.Msg.GetState() != pb.UploadState_UPLOAD_STATE_READY || resp.Msg.RejectReason != nil {
		t.Fatalf("READY：%v %v", err, resp)
	}
}

func TestEnumsMatchTheModuleValues(t *testing.T) {
	states := []media.UploadState{media.UploadPending, media.UploadUploaded, media.UploadReady, media.UploadRejected, media.UploadConfirmed, media.UploadDeleting, media.UploadDeleted}
	if bad := rpc.EnumMismatches[pb.UploadState](states); len(bad) != 0 {
		t.Fatal(bad)
	}
	reasons := []media.RejectReason{media.RejectUnrecognizedFormat, media.RejectSizeMismatch, media.RejectChecksumMismatch, media.RejectProcessingFailed, media.RejectExpired}
	if bad := rpc.EnumMismatches[pb.RejectReason](reasons); len(bad) != 0 {
		t.Fatal(bad)
	}
}

func TestWithoutAModuleEveryMethodIsUnavailable(t *testing.T) {
	e := newEnv(t, NewApp((*media.Module)(nil), rpc.Caller{}, nil, slog.New(slog.DiscardHandler)))
	ctx := t.Context()
	_, err1 := e.client.BeginUpload(ctx, signedIn(&pb.BeginUploadRequest{Size: 1, ContentType: "image/png", Md5: "m"}))
	_, err2 := e.client.CompleteUpload(ctx, signedIn(&pb.CompleteUploadRequest{StagedToken: token}))
	_, err3 := e.client.GetUpload(ctx, signedIn(&pb.GetUploadRequest{StagedToken: token}))
	for i, err := range []error{err1, err2, err3} {
		if connect.CodeOf(err) != connect.CodeUnavailable {
			t.Errorf("方法 %d：沒有接上模組回 %v，預期 unavailable", i, err)
		}
	}
}

func TestBeginUploadOverTheLimitIsInvalidArgumentAndIssuesNoURL(t *testing.T) {
	store := mediatest.NewMemoryStore()
	m := media.New(media.Deps{Logger: slog.New(slog.DiscardHandler), DB: &db.DB{}, Jobs: jobs.NewDiscard(), Store: store.ObjectStore(), NewID: uuid.NewV7, Now: time.Now})
	e := newEnv(t, NewApp(m, rpc.Caller{}, nil, slog.New(slog.DiscardHandler)))
	resp, err := e.client.BeginUpload(t.Context(), signedIn(&pb.BeginUploadRequest{Size: media.MaxPublicUploadSize + 1, ContentType: "image/png", Md5: "1B2M2Y8AsgTpgAmY7PhCfg=="}))
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("超過上限：%v", err)
	}
	if resp != nil {
		t.Fatalf("不該有回應：%v", resp)
	}
	if store.Presigns() != 0 {
		t.Fatalf("超過上限仍發了 %d 次預簽網址", store.Presigns())
	}
	var bad *errdetails.BadRequest
	var ce *connect.Error
	_ = errors.As(err, &ce)
	for _, d := range ce.Details() {
		if v, derr := d.Value(); derr == nil {
			if br, ok := v.(*errdetails.BadRequest); ok {
				bad = br
			}
		}
	}
	if bad == nil || len(bad.GetFieldViolations()) != 1 || bad.GetFieldViolations()[0].GetField() != "size" {
		t.Fatalf("BadRequest 應指向 size：%v", err)
	}
}

func TestBeginSecureUploadReturnsChunkPlan(t *testing.T) {
	exp := time.Date(2026, 11, 23, 1, 2, 3, 0, time.UTC)
	f := &fakeUploads{secureRes: media.SecureBeginResult{Token: "tok", ChunkSize: media.SecureChunkSize, ChunkCount: 3, ExpiresAt: exp}}
	e := newEnv(t, newApp(f, rpc.Caller{}, nil, slog.New(slog.DiscardHandler)))
	resp, err := e.client.BeginSecureUpload(t.Context(), signedIn(&pb.BeginSecureUploadRequest{Size: 9_000_000}))
	if err != nil {
		t.Fatal(err)
	}
	m := resp.Msg
	if m.GetStagedToken() != "tok" || m.GetChunkSize() != media.SecureChunkSize || m.GetChunkCount() != 3 || !m.GetExpireTime().AsTime().Equal(exp) {
		t.Fatalf("回應 = %v", m)
	}
	if len(f.secureSizes) != 1 || f.secureSizes[0] != 9_000_000 || f.who[0].AccountID != idfixture.Account(7) {
		t.Fatalf("模組收到 size %v、上傳者 %v", f.secureSizes, f.who)
	}
}

func TestBeginSecureUploadWithoutModuleIsUnavailable(t *testing.T) {
	e := newEnv(t, NewApp(nil, rpc.Caller{}, nil, slog.New(slog.DiscardHandler)))
	_, err := e.client.BeginSecureUpload(t.Context(), signedIn(&pb.BeginSecureUploadRequest{Size: 1}))
	if connect.CodeOf(err) != connect.CodeUnavailable {
		t.Fatalf("回 %v，預期 unavailable", err)
	}
}

func TestBeginSecureUploadWithoutKeyringIsUnavailable(t *testing.T) {
	sink := &errSink{}
	e := newEnv(t, newApp(&fakeUploads{err: media.ErrNoKeyring}, rpc.Caller{}, nil, slog.New(sink)))
	_, err := e.client.BeginSecureUpload(t.Context(), signedIn(&pb.BeginSecureUploadRequest{Size: 1}))
	if connect.CodeOf(err) != connect.CodeUnavailable {
		t.Fatalf("回 %v，預期 unavailable", err)
	}
	if strings.Contains(err.Error(), "KEK") {
		t.Errorf("錯誤訊息洩漏設定細節：%v", err)
	}
	if sink.n.Load() == 0 {
		t.Error("沒有 error 層級的 log")
	}
}

type errSink struct{ n atomic.Int32 }

func (l *errSink) Enabled(context.Context, slog.Level) bool { return true }
func (l *errSink) Handle(_ context.Context, r slog.Record) error {
	if r.Level >= slog.LevelError {
		l.n.Add(1)
	}
	return nil
}
func (l *errSink) WithAttrs([]slog.Attr) slog.Handler { return l }
func (l *errSink) WithGroup(string) slog.Handler      { return l }
