package delegation

import (
	"context"
	"log/slog"

	"google.golang.org/protobuf/proto"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"uuid"
)

func ParseRequestID(requestID string) (uuid.UUID, error) {
	id, err := rpc.ParseRequestID(requestID)
	if err != nil || id == nil {
		return uuid.UUID{}, rpc.RequiredField("request_id", "request_id 必填，而且必須是 UUIDv4")
	}
	return *id, nil
}

type Runner interface {
	DelegatedRead(ctx context.Context, c moddelegation.DelegatedCaller, read func(ctx context.Context, st seller.Store) error) error
	CheckDelegated(ctx context.Context, c moddelegation.DelegatedCaller) error
	DelegatedWrite(ctx context.Context, c moddelegation.DelegatedCaller, w moddelegation.DelegatedWrite, do func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) error) (moddelegation.DelegatedWriteResult, error)
	RecordDelegatedFailure(ctx context.Context, c moddelegation.DelegatedCaller, w moddelegation.DelegatedWrite, cause error)
	RecordDelegatedReplay(ctx context.Context, c moddelegation.DelegatedCaller, w moddelegation.DelegatedWrite, resourceID string) error
}

type Write[Resp proto.Message] struct {
	Procedure  string
	Request    proto.Message
	Audit      moddelegation.DelegatedWrite
	New        func() Resp
	ResourceOf func(Resp) string
}

func IdempotentWrite[T any, Resp proto.Message](ctx context.Context, runner Runner, idem rpc.IdempotencyStore, log *slog.Logger, c moddelegation.DelegatedCaller, w Write[Resp],
	do func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (T, error),
	respond func(ctx context.Context, v T, res moddelegation.DelegatedWriteResult) (Resp, error)) (Resp, error) {
	var zero Resp
	hash, err := rpc.RequestHash(w.Request)
	if err != nil {
		return zero, err
	}
	if err := runner.CheckDelegated(ctx, c); err != nil {
		runner.RecordDelegatedFailure(ctx, c, w.Audit, err)
		return zero, err
	}
	key := idempotency.Key{StoreID: c.Session.Target.StoreID, Method: w.Procedure, RequestID: w.Audit.RequestID}
	out, info, err := rpc.Idempotent(ctx, idem, key, hash, w.New, func(ctx context.Context) (Resp, error) {
		var v T
		res, err := runner.DelegatedWrite(ctx, c, w.Audit, func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) error {
			var err error
			v, err = do(ctx, st, actor)
			return err
		})
		if _, denied := moddelegation.DelegationDenialOf(err); denied {
			return zero, rpc.NotKept(err)
		}
		if err != nil {
			return zero, err
		}
		return respond(ctx, v, res)
	})
	switch {
	case err != nil:
		runner.RecordDelegatedFailure(ctx, c, w.Audit, rpc.AuditCause(err))
	case info.Replayed:
		resource := ""
		if w.ResourceOf != nil {
			resource = w.ResourceOf(out)
		}
		if rerr := runner.RecordDelegatedReplay(ctx, c, w.Audit, resource); rerr != nil {
			log.ErrorContext(ctx, "httpapi/delegation：重送的代行請求沒有寫進稽核", "procedure", w.Procedure, "err", rerr)
		}
	}
	return out, err
}
