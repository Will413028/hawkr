package rpc

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type stubStore struct {
	res idempotency.Result
	err error
}

func (s *stubStore) Run(ctx context.Context, _ idempotency.Key, _ []byte, codec idempotency.ErrorCodec, do func(ctx context.Context) ([]byte, error)) (idempotency.Result, error) {
	if s.err != nil || s.res.Replayed {
		return s.res, s.err
	}
	out, err := do(ctx)
	if err != nil {
		if !codec.Keep(err) {
			return idempotency.Result{}, err
		}
		b, eerr := codec.Encode(err)
		if eerr != nil {
			return idempotency.Result{}, eerr
		}
		kind, reason := codec.Classify(err)
		s.res = idempotency.Result{Error: b, ErrorKind: kind, ErrorReason: reason}
		return s.res, err
	}
	s.res = idempotency.Result{Response: out}
	return s.res, nil
}

func idemKey() idempotency.Key {
	return idempotency.Key{StoreID: idfixture.Store(1), Method: "/m", RequestID: uuid.NewV4()}
}

func newString() *wrapperspb.StringValue { return &wrapperspb.StringValue{} }

func reasonOf(t *testing.T, err error) (connect.Code, string, time.Duration) {
	t.Helper()
	ce := ConnectError(context.Background(), err)
	var reason string
	var wait time.Duration
	for _, d := range ce.Details() {
		v, derr := d.Value()
		if derr != nil {
			t.Fatal(derr)
		}
		switch m := v.(type) {
		case *errdetails.ErrorInfo:
			reason = m.GetReason()
		case *errdetails.RetryInfo:
			wait = m.GetRetryDelay().AsDuration()
		}
	}
	return ce.Code(), reason, wait
}

func TestInProgressIsAbortedWithItsReasonAndRetryInfo(t *testing.T) {
	_, info, err := Idempotent(context.Background(), &stubStore{err: idempotency.ErrInProgress}, idemKey(), nil, newString,
		func(context.Context) (*wrapperspb.StringValue, error) { return nil, nil })
	code, reason, wait := reasonOf(t, err)
	if code != connect.CodeAborted || reason != "REQUEST_IN_PROGRESS" || wait <= 0 || info.Err == nil {
		t.Fatalf("處理中 = %v %q %v，預期 aborted＋REQUEST_IN_PROGRESS＋RetryInfo", code, reason, wait)
	}
}

func TestReusedKeyIsInvalidArgumentWithItsReason(t *testing.T) {
	_, _, err := Idempotent(context.Background(), &stubStore{err: idempotency.ErrKeyReused}, idemKey(), nil, newString,
		func(context.Context) (*wrapperspb.StringValue, error) { return nil, nil })
	code, reason, _ := reasonOf(t, err)
	if code != connect.CodeInvalidArgument || reason != "IDEMPOTENCY_KEY_REUSED" {
		t.Fatalf("同鍵不同內容 = %v %q", code, reason)
	}
}

func TestIdempotencyErrorsCarryTheirOwnSentencePerLocale(t *testing.T) {
	cases := []struct {
		err  error
		l    uitext.Locale
		want string
	}{
		{idempotency.ErrInProgress, uitext.ZhTW, "相同的請求仍在處理中，請稍後再試。"},
		{idempotency.ErrInProgress, uitext.EN, "The same request is still being processed. Please try again shortly."},
		{idempotency.ErrKeyReused, uitext.ZhTW, "這個請求已用不同的內容送出過，請重新操作。"},
		{idempotency.ErrKeyReused, uitext.EN, "This request was already sent with different content. Please start the action again."},
	}
	for _, c := range cases {
		ctx := uitext.WithLocale(context.Background(), c.l)
		_, _, err := Idempotent(ctx, &stubStore{err: c.err}, idemKey(), nil, newString,
			func(context.Context) (*wrapperspb.StringValue, error) { return nil, nil })
		ce := ConnectError(ctx, err)
		var got string
		for _, d := range ce.Details() {
			v, derr := d.Value()
			if derr != nil {
				t.Fatal(derr)
			}
			if lm, ok := v.(*errdetails.LocalizedMessage); ok {
				got = lm.GetMessage()
			}
		}
		if got != c.want {
			t.Errorf("%v %v 的 LocalizedMessage = %q，預期 %q", c.err, c.l, got, c.want)
		}
	}
}

func TestAReplayedBusinessErrorComesBackAsTheFirstConnectError(t *testing.T) {
	s := &stubStore{}
	first := apperr.DeveloperOnly(apperr.KindVersionConflict, "the product was modified").WithReason(apperr.ReasonVersionConflict)
	_, info, err := Idempotent(context.Background(), s, idemKey(), nil, newString,
		func(context.Context) (*wrapperspb.StringValue, error) { return nil, first })
	if !errors.Is(err, first) || info.Replayed {
		t.Fatalf("第一次 = %v %+v，預期原本的錯誤", err, info)
	}
	s.res.Replayed = true
	called := false
	_, info, err = Idempotent(context.Background(), s, idemKey(), nil, newString,
		func(context.Context) (*wrapperspb.StringValue, error) { called = true; return nil, nil })
	code, reason, _ := reasonOf(t, err)
	if !info.Replayed || called || code != connect.CodeAborted || reason != "VERSION_CONFLICT" || ConnectError(context.Background(), err).Message() != "the product was modified" {
		t.Fatalf("重播 = %v %q %+v called=%v", code, reason, info, called)
	}
}

func TestAReplayedErrorKeepsTheSentenceTheCallerChose(t *testing.T) {
	first := apperr.ForUser(apperr.KindVersionConflict, uitext.TestMessage(uitext.EN, "Someone else changed this order"))
	c := errorCodec{ctx: context.Background()}
	b, err := c.Encode(first)
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := decodeError(context.Background(), b)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	var re *replayedError
	if !errors.As(replayed, &re) {
		t.Fatalf("err = %T", replayed)
	}
	for _, d := range re.ce.Details() {
		v, err := d.Value()
		if err != nil {
			t.Fatal(err)
		}
		if m, ok := v.(*errdetails.LocalizedMessage); ok {
			got = append(got, m.GetLocale()+":"+m.GetMessage())
		}
	}
	if len(got) != 1 || got[0] != "en:Someone else changed this order" {
		t.Errorf("重播的句子 = %v", got)
	}
}

func TestOnlyBusinessErrorsAreKept(t *testing.T) {
	c := errorCodec{ctx: context.Background()}
	for _, err := range []error{apperr.DeveloperOnly(apperr.KindNotFound, "x"), apperr.DeveloperOnly(apperr.KindVersionConflict, "x"), apperr.DeveloperOnly(apperr.KindAlreadyExists, "x"), apperr.DeveloperOnly(apperr.KindFailedPrecondition, "x"), apperr.DeveloperOnly(apperr.KindPermissionDenied, "x")} {
		if !c.Keep(err) {
			t.Errorf("%v 應保存", err)
		}
	}
	if c.Keep(NotKept(apperr.DeveloperOnly(apperr.KindPermissionDenied, "x"))) {
		t.Error("NotKept 包起來的錯誤不應保存")
	}
	for _, err := range []error{apperr.DeveloperOnly(apperr.KindInvalidInput, "x"), apperr.DeveloperOnly(apperr.KindUnavailable, "x"), apperr.DeveloperOnly(apperr.KindUnauthenticated, "x"), errors.New("內部"), context.Canceled} {
		if c.Keep(err) {
			t.Errorf("%v 不應保存", err)
		}
	}
}

func TestAReplayedResponseIsTheStoredMessage(t *testing.T) {
	stored, err := proto.Marshal(wrapperspb.String("第一次"))
	if err != nil {
		t.Fatal(err)
	}
	called := false
	out, info, err := Idempotent(context.Background(), &stubStore{res: idempotency.Result{Replayed: true, Response: stored}}, idemKey(), nil, newString,
		func(context.Context) (*wrapperspb.StringValue, error) {
			called = true
			return wrapperspb.String("現在"), nil
		})
	if err != nil || !info.Replayed || called || out.GetValue() != "第一次" {
		t.Fatalf("重播 = %v %+v %v called=%v", out, info, err, called)
	}
}

func TestRequestHashIgnoresTheRequestIDOnly(t *testing.T) {
	a, err := RequestHash(&errdetails.RequestInfo{RequestId: "1", ServingData: "x"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := RequestHash(&errdetails.RequestInfo{RequestId: "2", ServingData: "x"})
	c, _ := RequestHash(&errdetails.RequestInfo{RequestId: "1", ServingData: "y"})
	if string(a) != string(b) || string(a) == string(c) || len(a) != 32 {
		t.Fatal("雜湊應只忽略 request_id")
	}
	if _, err := RequestHash(wrapperspb.String("x")); err == nil {
		t.Fatal("沒有 request_id 的訊息應回錯誤")
	}
}
