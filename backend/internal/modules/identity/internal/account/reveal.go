package account

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/reveal"
)

const revealAuditTarget = "account"

func (m *Service) AdminRevealEmail(ctx context.Context, actor adminaudit.Actor, accountID ids.AccountID, grounds reveal.ContactGrounds) (string, error) {
	if err := grounds.Validate(); err != nil {
		return "", err
	}
	var email string
	err := m.d.DB.InTx(ctx, func(ctx context.Context) error {
		a, err := m.Account(ctx, accountID)
		if err != nil {
			return err
		}
		if a.Deleted {
			return apperr.ForUser(apperr.KindNotFound, text.IdentityRevealAccountNotFound(text.IdentityRevealAccountNotFoundArgs{Id: accountID.String()}))
		}
		email = a.Email
		return m.d.Audit.Record(ctx, revealEntry(actor, accountID, grounds))
	})
	if err != nil {
		return "", err
	}
	return email, nil
}

func revealEntry(actor adminaudit.Actor, accountID ids.AccountID, grounds reveal.ContactGrounds) adminaudit.Entry {
	return adminaudit.Entry{Actor: actor, TargetType: revealAuditTarget, TargetID: accountID.String(), Detail: grounds.AuditDetail()}
}
