package characterize

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

type Caller int

const (
	Anonymous Caller = iota
	Buyer
	Admin

	Seller
	Seller2
	Buyer2
)

var (
	ErrUnauthenticated = errors.New("未登入")
	ErrPermission      = errors.New("權限不足")
	ErrNotFound        = errors.New("不存在")
	ErrInvalid         = errors.New("輸入不合法")
	ErrConflict        = errors.New("版本衝突")

	ErrRejected = errors.New("業務層拒絕")
)

type T interface {
	Helper()
	Error(args ...any)
	Errorf(format string, args ...any)
	Fatalf(format string, args ...any)
}

type Scenario[D any] struct {
	Name string
	Run  func(ctx context.Context, t T, d D)
}

const scenarioTimeout = 30 * time.Second

func Run[D any](t *testing.T, d D, list []Scenario[D]) {
	t.Helper()
	if len(list) == 0 {
		t.Fatal("沒有任何情境")
	}
	for _, s := range list {
		t.Run(s.Name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), scenarioTimeout)
			defer cancel()
			s.Run(ctx, t, d)
		})
	}
}

func Probe[D any](d D, s Scenario[D]) (failures []string) {
	p := &probe{}
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(probeStop); !ok {
				panic(r)
			}
		}
		failures = p.failures
	}()
	ctx, cancel := context.WithTimeout(context.Background(), scenarioTimeout)
	defer cancel()
	s.Run(ctx, p, d)
	return p.failures
}

type probe struct{ failures []string }

type probeStop struct{}

func (p *probe) Helper() {}

func (p *probe) Error(args ...any) { p.failures = append(p.failures, fmt.Sprint(args...)) }

func (p *probe) Errorf(format string, args ...any) {
	p.failures = append(p.failures, fmt.Sprintf(format, args...))
}

func (p *probe) Fatalf(format string, args ...any) {
	p.Errorf(format, args...)
	panic(probeStop{})
}

func WantKind(t T, err, kind error) {
	t.Helper()
	if !errors.Is(err, kind) {
		t.Fatalf("err = %v，預期 %v", err, kind)
	}
}

func Nonce() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

type Result[V any] struct {
	v   V
	err error
}

func Ret[V any](v V, err error) Result[V] { return Result[V]{v, err} }

func Must[V any](t T, res Result[V]) V {
	t.Helper()
	if res.err != nil {
		t.Fatalf("%v", res.err)
	}
	return res.v
}

func ConnectKind(err error) error {
	if err == nil {
		return nil
	}
	var k error
	switch connect.CodeOf(err) {
	case connect.CodeUnauthenticated:
		k = ErrUnauthenticated
	case connect.CodePermissionDenied:
		k = ErrPermission
	case connect.CodeNotFound:
		k = ErrNotFound
	case connect.CodeInvalidArgument:
		k = ErrInvalid
	case connect.CodeAborted, connect.CodeAlreadyExists:
		k = ErrConflict
	case connect.CodeCanceled, connect.CodeUnknown, connect.CodeDeadlineExceeded,
		connect.CodeResourceExhausted, connect.CodeFailedPrecondition, connect.CodeOutOfRange,
		connect.CodeUnimplemented, connect.CodeInternal, connect.CodeUnavailable, connect.CodeDataLoss:
		return err
	default:
		return err
	}
	return apperr.WithCause(k, err)
}
