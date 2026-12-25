package delegation

import (
	"context"
	"log/slog"

	"google.golang.org/protobuf/proto"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
)

func ParseRequestID(requestID string) (uuid.UUID, error) {
	id, err := rpc.ParseRequestID(requestID)
	if err != nil || id == nil {
		return uuid.UUID{}, rpc.DeveloperFieldError("request_id", "request_id is required and must be a UUIDv4")
	}
	return *id, nil
}

type Runner interface {
	DelegatedRead(ctx context.Context, c moddelegation.DelegatedCaller, resourceID string, read func(ctx context.Context, st seller.Store) error) error
	CheckDelegated(ctx context.Context, c moddelegation.DelegatedCaller) error
	DelegatedWrite(ctx context.Context, c moddelegation.DelegatedCaller, w moddelegation.DelegatedWrite, do func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) error) error
	RecordDelegatedFailure(ctx context.Context, c moddelegation.DelegatedCaller, w moddelegation.DelegatedWrite, cause error)
	RecordDelegatedReplay(ctx context.Context, c moddelegation.DelegatedCaller, w moddelegation.DelegatedWrite) error
}

type Write[Resp proto.Message] struct {
	Procedure string
	Request   proto.Message
	Audit     moddelegation.DelegatedWrite
	New       func() Resp
}

func IdempotentWrite[Resp proto.Message](ctx context.Context, runner Runner, idem rpc.IdempotencyStore, log *slog.Logger, c moddelegation.DelegatedCaller, w Write[Resp],
	do func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (Resp, error)) (Resp, error) {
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
		var resp Resp
		err := runner.DelegatedWrite(ctx, c, w.Audit, func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) error {
			var err error
			resp, err = do(ctx, st, actor)
			return err
		})
		if _, denied := moddelegation.DelegationDenialOf(err); denied {
			return zero, rpc.NotKept(err)
		}
		if err != nil {
			return zero, err
		}
		return resp, nil
	})
	switch {
	case info.Replayed:
		if rerr := runner.RecordDelegatedReplay(ctx, c, w.Audit); rerr != nil {
			log.ErrorContext(ctx, "httpapi/delegation：重送的代行請求沒有寫進稽核", "procedure", w.Procedure, "err", rerr)
		}
	case err != nil:
		runner.RecordDelegatedFailure(ctx, c, w.Audit, err)
	}
	return out, err
}
