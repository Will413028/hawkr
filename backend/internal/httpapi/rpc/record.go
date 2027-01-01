package rpc

import (
	"context"
	"errors"
	"slices"
	"sync"

	"connectrpc.com/connect"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

type Outcome struct {
	Procedure   string
	Code        string
	Reason      string
	Err         error
	Principal   *identity.Principal
	Fault       bool
	DBTimeLimit bool
	Planned     bool
}

type RequestRecord struct {
	mu sync.Mutex
	o  Outcome
}

type plannedEnd struct{ error }

func (e *plannedEnd) Unwrap() error { return e.error }

func PlannedEnd(err error) error { return &plannedEnd{err} }

type recordKey struct{}

func WithRequestRecord(ctx context.Context, rec *RequestRecord) context.Context {
	return context.WithValue(ctx, recordKey{}, rec)
}

func RecordFrom(ctx context.Context) *RequestRecord {
	rec, _ := ctx.Value(recordKey{}).(*RequestRecord)
	return rec
}

func (r *RequestRecord) update(f func(*Outcome)) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	f(&r.o)
}

func (r *RequestRecord) Outcome() Outcome {
	var out Outcome
	r.update(func(o *Outcome) { out = *o })
	return out
}

func (r *RequestRecord) SetPrincipal(p identity.Principal) {
	r.update(func(o *Outcome) { o.Principal = &p })
}

func (r *RequestRecord) SetProcedure(procedure string) {
	r.update(func(o *Outcome) { o.Procedure = procedure })
}

func (r *RequestRecord) Fail(err error) {
	r.update(func(o *Outcome) {
		o.Err = err
		o.Reason = errorReason(err)
	})
}

func (r *RequestRecord) FailDBTimeLimit(err error) {
	r.update(func(o *Outcome) {
		o.Err = err
		o.DBTimeLimit = true
	})
}

func (r *RequestRecord) Reject(ce *connect.Error, cause error) {
	r.update(func(o *Outcome) {
		o.Code = ce.Code().String()
		if cause != nil {
			o.Err = cause
			o.Reason = errorReason(cause)
		}
	})
}

func (r *RequestRecord) finish(c converted, err error) {
	r.update(func(o *Outcome) {
		o.Code = codeOK
		if c.err == nil {
			return
		}
		o.Code = c.err.Code().String()
		o.Err = err
		o.Reason = errorReason(err)
		o.Fault = c.internal
		o.DBTimeLimit = c.dbTimeLimit
		var planned *plannedEnd
		o.Planned = errors.As(err, &planned)
	})
}

func errorReason(err error) string {
	var ae *apperr.Error
	if errors.As(err, &ae) && ae.Reason != (apperr.Reason{}) {
		return ae.Reason.String()
	}
	return ""
}

func IsServerError(code connect.Code) bool { return slices.Contains(serverErrorCodes, code) }

func IsServerErrorName(name string) bool {
	return slices.ContainsFunc(serverErrorCodes, func(c connect.Code) bool { return c.String() == name })
}
