package purge

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type RecipientArgs struct {
	AccountID ids.AccountID `json:"account_id"`
	Audience  string        `json:"audience,omitempty"`
	StoreID   ids.StoreID   `json:"store_id,omitzero"`
}

func (RecipientArgs) Kind() string { return "notification.purge_recipient" }

func (RecipientArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(10) }

func (a RecipientArgs) validate() error {
	switch {
	case a.AccountID.IsZero():
		return fmt.Errorf("清除範圍的帳號 %s 不合法", a.AccountID)
	case a.Audience != "" && a.Audience != string(model.AudienceBuyer) && a.Audience != string(model.AudienceStore):
		return fmt.Errorf("清除範圍的受眾 %q 不合法", a.Audience)
	case !a.StoreID.IsZero() && a.Audience != string(model.AudienceStore):
		return fmt.Errorf("清除範圍的店 %s 只能搭配 STORE 受眾", a.StoreID)
	}
	return nil
}

func (a RecipientArgs) scope() (audience *string, storeID *ids.StoreID) {
	if a.Audience != "" {
		audience = &a.Audience
	}
	if !a.StoreID.IsZero() {
		storeID = &a.StoreID
	}
	return audience, storeID
}

type ownedRow[I any] struct {
	id        I
	accounts  []ids.AccountID
	stores    []ids.StoreID
	keepsLink bool
}

var (
	recipientDeliveryHolds  = retention.Policy[ownedRow[ids.DeliveryID]]{Job: "notification.purge_recipient", Accounts: ownerAccounts[ids.DeliveryID], Stores: ownerStores[ids.DeliveryID]}
	recipientIntentHolds    = retention.Policy[ownedRow[ids.NotificationIntentID]]{Job: "notification.purge_recipient", Accounts: ownerAccounts[ids.NotificationIntentID], Stores: ownerStores[ids.NotificationIntentID]}
	recipientInboxItemHolds = retention.Policy[ownedRow[ids.InboxItemID]]{Job: "notification.purge_recipient", Accounts: ownerAccounts[ids.InboxItemID], Stores: ownerStores[ids.InboxItemID]}
)

func ownerAccounts[I any](r ownedRow[I]) []ids.AccountID { return r.accounts }

func ownerStores[I any](r ownedRow[I]) []ids.StoreID { return r.stores }

type recipientStep[I any] struct {
	holds retention.Policy[ownedRow[I]]
	name  string
	lock  func(q *store.Queries, after I) ([]ownedRow[I], error)
	apply func(q *store.Queries, rows []ownedRow[I]) error
}

func (s *Service) Recipient(ctx context.Context, a RecipientArgs) error {
	if err := a.validate(); err != nil {
		return err
	}
	audience, storeID := a.scope()
	var scopeStores []ids.StoreID
	if storeID != nil {
		scopeStores = []ids.StoreID{*storeID}
	}
	steps := []func() error{
		drainRecipient(ctx, s, a.AccountID, scopeStores, recipientStep[ids.NotificationIntentID]{recipientIntentHolds, "意圖參數", func(q *store.Queries, after ids.NotificationIntentID) ([]ownedRow[ids.NotificationIntentID], error) {
			rows, err := q.LockRecipientIntents(ctx, store.LockRecipientIntentsParams{AfterID: after.UUID(), AccountID: &a.AccountID, Audience: audience, StoreID: ids.UUIDPtr(storeID), MaxRows: batchSize})
			list := make([]ownedRow[ids.NotificationIntentID], len(rows))
			for i, r := range rows {
				list[i] = ownedRow[ids.NotificationIntentID]{id: r.ID, stores: optionalStore(r.RecipientStoreID)}
			}
			return list, err
		}, func(q *store.Queries, rows []ownedRow[ids.NotificationIntentID]) error {
			return q.ScrubIntentsParams(ctx, ids.UUIDs(rowIDs(rows)))
		}}),
		drainRecipient(ctx, s, a.AccountID, scopeStores, recipientStep[ids.DeliveryID]{recipientDeliveryHolds, "投遞紀錄的送出文字", func(q *store.Queries, after ids.DeliveryID) ([]ownedRow[ids.DeliveryID], error) {
			rows, err := q.LockRecipientDeliveryText(ctx, store.LockRecipientDeliveryTextParams{AfterID: after.UUID(), AccountID: a.AccountID, Audience: audience, StoreID: ids.UUIDPtr(storeID), MaxRows: batchSize})
			list := make([]ownedRow[ids.DeliveryID], len(rows))
			for i, r := range rows {
				list[i] = ownedRow[ids.DeliveryID]{id: r.ID, stores: optionalStore(r.StoreID)}
			}
			return list, err
		}, func(q *store.Queries, rows []ownedRow[ids.DeliveryID]) error {
			return q.ScrubDeliveriesText(ctx, ids.UUIDs(rowIDs(rows)))
		}}),
		drainRecipient(ctx, s, a.AccountID, scopeStores, recipientStep[ids.InboxItemID]{recipientInboxItemHolds, "收件匣列", func(q *store.Queries, after ids.InboxItemID) ([]ownedRow[ids.InboxItemID], error) {
			rows, err := q.LockRecipientInboxItems(ctx, store.LockRecipientInboxItemsParams{AfterID: after.UUID(), AccountID: a.AccountID, Audience: audience, StoreID: ids.UUIDPtr(storeID), MaxRows: batchSize})
			list := make([]ownedRow[ids.InboxItemID], len(rows))
			for i, r := range rows {
				list[i] = ownedRow[ids.InboxItemID]{id: r.ID, stores: optionalStore(r.StoreID), keepsLink: r.KeepsLink}
			}
			return list, err
		}, func(q *store.Queries, rows []ownedRow[ids.InboxItemID]) error {
			var keep, drop []ownedRow[ids.InboxItemID]
			for _, r := range rows {
				if r.keepsLink {
					keep = append(keep, r)
				} else {
					drop = append(drop, r)
				}
			}
			if len(keep) > 0 {
				if err := q.BlankInboxItemsByID(ctx, ids.UUIDs(rowIDs(keep))); err != nil {
					return err
				}
			}
			_, err := q.DeleteInboxItemsByID(ctx, ids.UUIDs(rowIDs(drop)))
			return err
		}}),
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	if storeID != nil {
		return nil
	}
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		rows, err := q.LockAccountPreferenceOverrides(ctx, store.LockAccountPreferenceOverridesParams{AccountID: a.AccountID, Audience: audience})
		if err != nil || len(rows) == 0 {
			return err
		}
		releasable, err := recipientIntentHolds.Releasable(ctx, s.gate, ownedRow[ids.NotificationIntentID]{accounts: []ids.AccountID{a.AccountID}})
		if err != nil || !releasable {
			return err
		}
		return q.DeleteAccountPreferenceOverrides(ctx, store.DeleteAccountPreferenceOverridesParams{AccountID: a.AccountID, Audience: audience})
	})
	if err != nil {
		return fmt.Errorf("清除偏好：%w", err)
	}
	return nil
}

func drainRecipient[I any](ctx context.Context, s *Service, accountID ids.AccountID, scopeStores []ids.StoreID, step recipientStep[I]) func() error {
	return func() error {
		_, err := retention.Drain(ctx, s.d.DB, s.gate, step.holds, batchSize,
			func(ctx context.Context, after I) ([]ownedRow[I], error) {
				rows, err := step.lock(store.New(s.d.DB.Conn(ctx)), after)
				if err != nil {
					return nil, err
				}
				scoped := make([]ownedRow[I], len(rows))
				for i, r := range rows {
					scoped[i] = ownedRow[I]{id: r.id, keepsLink: r.keepsLink, accounts: append([]ids.AccountID{accountID}, r.accounts...), stores: append(slices.Clone(scopeStores), r.stores...)}
				}
				return scoped, nil
			},
			func(r ownedRow[I]) I { return r.id },
			func(ctx context.Context, free, _ []ownedRow[I]) (int64, error) {
				if len(free) == 0 {
					return 0, nil
				}
				return int64(len(free)), step.apply(store.New(s.d.DB.Conn(ctx)), free)
			})
		if err != nil {
			return fmt.Errorf("清除%s：%w", step.name, err)
		}
		return nil
	}
}

func rowIDs[I any](rows []ownedRow[I]) []I {
	batch := make([]I, len(rows))
	for i, r := range rows {
		batch[i] = r.id
	}
	return batch
}

func optionalStore(id *ids.StoreID) []ids.StoreID {
	if id == nil {
		return nil
	}
	return []ids.StoreID{*id}
}

type recipientWorker struct {
	river.WorkerDefaults[RecipientArgs]
	svc *Service
}

func (w *recipientWorker) Work(ctx context.Context, job *river.Job[RecipientArgs]) error {
	return w.svc.Recipient(ctx, job.Args)
}

func (w *recipientWorker) Timeout(*river.Job[RecipientArgs]) time.Duration { return 5 * time.Minute }
