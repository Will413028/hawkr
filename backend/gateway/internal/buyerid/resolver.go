package buyerid

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/Will413028/hawkr/gateway/internal/calleridentity"

	"github.com/Will413028/hawkr/go-pkg/identity"
	pb "github.com/Will413028/hawkr/go-pkg/proto/buyer"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var ErrNoCurrentBuyer = errors.New("buyerid: account has no current buyer")

type BuyerGetter interface {
	GetProfile(ctx context.Context, accountID int64) (*pb.BuyerInfo, error)
}

type GetterFunc func(ctx context.Context, accountID int64) (*pb.BuyerInfo, error)

func (f GetterFunc) GetProfile(ctx context.Context, accountID int64) (*pb.BuyerInfo, error) {
	return f(ctx, accountID)
}

type Resolver struct{ buyer BuyerGetter }

func New(buyer BuyerGetter) *Resolver { return &Resolver{buyer: buyer} }

func (r *Resolver) CurrentBuyerID(ctx context.Context, accountID identity.AccountID) (identity.BuyerID, error) {
	rawAccountID := int64(accountID)

	if caller, ok := calleridentity.From(ctx); ok && !caller.IsAdmin && caller.AccountID == rawAccountID {
		if caller.BuyerID == 0 {
			return 0, ErrNoCurrentBuyer
		}
		return identity.BuyerID(caller.BuyerID), nil
	}

	resp, err := r.buyer.GetProfile(ctx, rawAccountID)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return 0, ErrNoCurrentBuyer
		}
		return 0, err
	}

	if resp == nil || resp.GetId() == "" {
		return 0, ErrNoCurrentBuyer
	}
	id, perr := strconv.ParseInt(resp.GetId(), 10, 64)
	if perr != nil || id == 0 {
		return 0, fmt.Errorf("buyerid: buyer module returned empty identity for account %d", rawAccountID)
	}
	return identity.BuyerID(id), nil
}
