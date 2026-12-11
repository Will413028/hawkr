package rpc

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/genproto/googleapis/rpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const inProgressRetry = time.Second

type IdempotencyStore interface {
	Run(ctx context.Context, key idempotency.Key, hash []byte, codec idempotency.ErrorCodec, do func(ctx context.Context) ([]byte, error)) (idempotency.Result, error)
}

func RequestHash(req proto.Message) ([]byte, error) {
	m := proto.Clone(req)
	r := m.ProtoReflect()
	f := r.Descriptor().Fields().ByName("request_id")
	if f == nil {
		return nil, fmt.Errorf("rpc：%s 沒有 request_id", r.Descriptor().FullName())
	}
	r.Clear(f)
	b, err := proto.MarshalOptions{Deterministic: true}.Marshal(m)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(append([]byte(string(r.Descriptor().FullName())+"\x00"), b...))
	return sum[:], nil
}

type Idempotency struct {
	Replayed bool
	Err      error
}

func Idempotent[Resp proto.Message](ctx context.Context, s IdempotencyStore, key idempotency.Key, hash []byte, newResp func() Resp, do func(ctx context.Context) (Resp, error)) (Resp, Idempotency, error) {
	var zero Resp
	res, err := s.Run(ctx, key, hash, errorCodec{ctx: ctx}, func(ctx context.Context) ([]byte, error) {
		out, err := do(ctx)
		if err != nil {
			return nil, err
		}
		return proto.Marshal(out)
	})
	switch {
	case errors.Is(err, idempotency.ErrInProgress):
		e := apperr.VersionConflict("%s", text.IdempotencyRequestInProgress(uitext.LocaleFrom(ctx))).WithReason(apperr.ReasonRequestInProgress)
		e.RetryAfter = inProgressRetry
		return zero, Idempotency{Err: e}, e
	case errors.Is(err, idempotency.ErrKeyReused):
		e := apperr.InvalidInput("%s", text.IdempotencyKeyReused(uitext.LocaleFrom(ctx))).WithReason(apperr.ReasonIdempotencyKeyReused)
		return zero, Idempotency{Err: e}, e
	case err != nil:
		return zero, Idempotency{Err: err}, err
	}
	if res.Error != nil {
		replayed, derr := decodeError(res.Error)
		if derr != nil {
			return zero, Idempotency{Err: derr}, derr
		}
		return zero, Idempotency{Replayed: res.Replayed, Err: replayed}, replayed
	}
	out := newResp()
	if err := proto.Unmarshal(res.Response, out); err != nil {
		return zero, Idempotency{Err: err}, err
	}
	return out, Idempotency{Replayed: res.Replayed}, nil
}

var keptKinds = map[apperr.Kind]bool{
	apperr.KindNotFound:           true,
	apperr.KindVersionConflict:    true,
	apperr.KindAlreadyExists:      true,
	apperr.KindFailedPrecondition: true,
	apperr.KindPermissionDenied:   true,
}

type errorCodec struct{ ctx context.Context }

type notKept struct{ error }

func (e notKept) Unwrap() error { return e.error }

func NotKept(err error) error {
	if err == nil {
		return nil
	}
	return notKept{err}
}

func (errorCodec) Keep(err error) bool {
	var nk notKept
	if errors.As(err, &nk) {
		return false
	}
	var ae *apperr.Error
	return errors.As(err, &ae) && keptKinds[ae.Kind()]
}

func (c errorCodec) Encode(err error) ([]byte, error) {
	ce := ConnectError(c.ctx, err)
	st := &status.Status{Code: int32(ce.Code()), Message: ce.Message()} //nolint:gosec // connect.Code 只有 0 到 16
	for _, d := range ce.Details() {
		v, err := d.Value()
		if err != nil {
			return nil, err
		}
		a, err := anypb.New(v)
		if err != nil {
			return nil, err
		}
		st.Details = append(st.Details, a)
	}
	return proto.Marshal(st)
}

type replayedError struct{ ce *connect.Error }

func (e *replayedError) Error() string { return e.ce.Error() }

func decodeError(b []byte) (error, error) {
	var st status.Status
	if err := proto.Unmarshal(b, &st); err != nil {
		return nil, err
	}
	ce := connect.NewError(connect.Code(st.GetCode()), errors.New(st.GetMessage())) //nolint:gosec // 存入時就是 connect.Code
	for _, a := range st.GetDetails() {
		d, err := connect.NewErrorDetail(a)
		if err != nil {
			return nil, err
		}
		ce.AddDetail(d)
	}
	return &replayedError{ce: ce}, nil
}

func AuditCause(err error) error {
	var re *replayedError
	if !errors.As(err, &re) {
		return err
	}
	msg := re.ce.Message()
	var e *apperr.Error
	switch re.ce.Code() {
	case connect.CodeNotFound:
		e = apperr.NotFound("%s", msg)
	case connect.CodeAborted:
		e = apperr.VersionConflict("%s", msg)
	case connect.CodeAlreadyExists:
		e = apperr.AlreadyExists("%s", msg)
	case connect.CodeFailedPrecondition:
		e = apperr.FailedPrecondition("%s", msg)
	case connect.CodePermissionDenied:
		e = apperr.PermissionDenied("%s", msg)
	case connect.CodeCanceled, connect.CodeUnknown, connect.CodeInvalidArgument, connect.CodeDeadlineExceeded, connect.CodeResourceExhausted,
		connect.CodeOutOfRange, connect.CodeUnimplemented, connect.CodeInternal, connect.CodeUnavailable, connect.CodeDataLoss, connect.CodeUnauthenticated:
		return err
	default:
		return err
	}
	for _, d := range re.ce.Details() {
		v, derr := d.Value()
		info, ok := v.(*errdetails.ErrorInfo)
		if derr != nil || !ok {
			continue
		}
		for _, r := range apperr.Reasons() {
			if r.String() == info.GetReason() {
				return e.WithReason(r)
			}
		}
	}
	return e
}
