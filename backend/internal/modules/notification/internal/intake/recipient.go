package intake

import (
	"context"
	"fmt"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Checks struct {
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

func CheckRecipient(ctx context.Context, c Checks, audience model.Audience, accountID ids.AccountID, storeID uuid.UUID) (Gone, error) {
	account, err := c.Accounts.Account(ctx, accountID)
	if err != nil {
		if apperr.KindOf(err) == apperr.KindNotFound {
			return GoneNoAccount, nil
		}
		return GoneNone, fmt.Errorf("讀取收件帳號：%w", err)
	}
	if account.Deleted {
		return GoneAccountDeleted, nil
	}
	switch audience {
	case model.AudienceBuyer:
		closed, err := c.Buyers.ClosedByAccount(ctx, accountID)
		switch {
		case apperr.KindOf(err) == apperr.KindNotFound:
			return GoneNoBuyer, nil
		case err != nil:
			return GoneNone, fmt.Errorf("讀取收件買家：%w", err)
		case closed:
			return GoneBuyerClosed, nil
		}
		return GoneNone, nil
	case model.AudienceStore:
		err := c.Stores.RequireNotRetired(ctx, storeID)
		switch {
		case apperr.KindOf(err) == apperr.KindNotFound:
			return GoneStoreRetired, nil
		case err != nil:
			return GoneNone, fmt.Errorf("讀取收件店家：%w", err)
		}
		return GoneNone, nil
	default:
		return GoneNone, fmt.Errorf("通知受眾 %q 不合法", audience)
	}
}
