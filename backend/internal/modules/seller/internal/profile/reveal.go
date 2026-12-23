package profile

import (
	"context"
	"strconv"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/reveal"
)

const revealAuditTarget = "store"

func (s *Service) AdminRevealContact(ctx context.Context, actor adminaudit.Actor, storeID int64, grounds reveal.ContactGrounds) (model.Store, error) {
	if err := grounds.Validate(); err != nil {
		return model.Store{}, err
	}
	var out model.Store
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		var err error
		if out, err = s.Store(ctx, storeID); err != nil {
			return err
		}
		return s.d.Audit.Record(ctx, revealEntry(actor, storeID, grounds))
	})
	if err != nil {
		return model.Store{}, err
	}
	return out, nil
}

func revealEntry(actor adminaudit.Actor, storeID int64, grounds reveal.ContactGrounds) adminaudit.Entry {
	return adminaudit.Entry{Actor: actor, TargetType: revealAuditTarget, TargetID: strconv.FormatInt(storeID, 10), Detail: grounds.AuditDetail()}
}
