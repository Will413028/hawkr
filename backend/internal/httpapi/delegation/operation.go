package delegation

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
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
	DelegatedWrite(ctx context.Context, c moddelegation.DelegatedCaller, w moddelegation.DelegatedWrite, do func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) error) (moddelegation.DelegatedWriteResult, error)
}
