package intake

import (
	"context"
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

type Locks struct {
	Accounts Accounts
	Buyers   Buyers
	Stores   Stores
}

type Gone string

const (
	GoneNone           Gone = ""
	GoneNoAccount      Gone = "no_account"
	GoneAccountDeleted Gone = "account_deleted"
	GoneNoBuyer        Gone = "no_buyer"
	GoneBuyerClosed    Gone = "buyer_closed"
	GoneStoreRetired   Gone = "store_retired"
)

func LockRecipient(ctx context.Context, l Locks, audience model.Audience, accountID, storeID int64) (Gone, error) {
	deleted, err := l.Accounts.ShareLockAccount(ctx, accountID)
	if err != nil {
		if apperr.KindOf(err) == apperr.KindNotFound {
			return GoneNoAccount, nil
		}
		return GoneNone, fmt.Errorf("鎖定收件帳號：%w", err)
	}
	if deleted {
		return GoneAccountDeleted, nil
	}
	switch audience {
	case model.AudienceBuyer:
		closed, err := l.Buyers.ShareLockByAccount(ctx, accountID)
		switch {
		case apperr.KindOf(err) == apperr.KindNotFound:
			return GoneNoBuyer, nil
		case err != nil:
			return GoneNone, fmt.Errorf("鎖定收件買家：%w", err)
		case closed:
			return GoneBuyerClosed, nil
		}
		return GoneNone, nil
	case model.AudienceStore:
		err := l.Stores.LockNotRetired(ctx, storeID)
		switch {
		case apperr.KindOf(err) == apperr.KindNotFound:
			return GoneStoreRetired, nil
		case err != nil:
			return GoneNone, fmt.Errorf("鎖定收件店家：%w", err)
		}
		return GoneNone, nil
	default:
		return GoneNone, fmt.Errorf("通知受眾 %q 不合法", audience)
	}
}
