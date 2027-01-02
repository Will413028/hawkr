package post

import (
	"context"
	"errors"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type failingStores struct{ err error }

func (s failingStores) Store(context.Context, ids.StoreID) (seller.Store, error) {
	return seller.Store{}, s.err
}

func TestOwnerAuthorizerDeniesOnlyPermanentLossOfTheRight(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		err    error
		denied bool
	}{
		{"no right", apperr.DeveloperOnly(apperr.KindPermissionDenied, "suspended"), true},
		{"store gone", apperr.DeveloperOnly(apperr.KindNotFound, "store closed"), true},
		{"precondition missing", apperr.DeveloperOnly(apperr.KindFailedPrecondition, "pending deletion"), false},
		{"transient", errors.New("連線中斷"), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			denied, err := ownerAuthority(context.Background(), failingStores{err: c.err}, idfixture.Store(1))
			if denied != c.denied {
				t.Fatalf("denied = %v，要 %v：%v", denied, c.denied, err)
			}
			if err == nil {
				t.Fatal("錯誤不能被吞掉")
			}
		})
	}
}
