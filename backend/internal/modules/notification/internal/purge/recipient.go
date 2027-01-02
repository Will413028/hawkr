package purge

import (
	"context"
	"fmt"
	"slices"
	"time"
	"uuid"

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

type ownedRow struct {
	id        uuid.UUID
	accounts  []ids.AccountID
	stores    []ids.StoreID
	keepsLink bool
}

var recipientHolds = retention.Policy[ownedRow]{
	Job:      "notification.purge_recipient",
	Accounts: func(r ownedRow) []ids.AccountID { return r.accounts },
	Stores:   func(r ownedRow) []ids.StoreID { return r.stores },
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
	steps := []struct {
		name  string
		lock  func(q *store.Queries, after uuid.UUID) ([]ownedRow, error)
		apply func(q *store.Queries, rows []ownedRow) error
	}{
		{"意圖參數", func(q *store.Queries, after uuid.UUID) ([]ownedRow, error) {
			rows, err := q.LockRecipientIntents(ctx, store.LockRecipientIntentsParams{AfterID: after, AccountID: a.AccountID, Audience: audience, StoreID: ids.UUIDPtr(storeID), MaxRows: batchSize})
			list := make([]ownedRow, len(rows))
			for i, r := range rows {
				list[i] = ownedRow{id: r.ID, accounts: ids.FromSlice[ids.AccountID](r.AccountIds), stores: ids.FromSlice[ids.StoreID](r.StoreIds)}
			}
			return list, err
		}, func(q *store.Queries, rows []ownedRow) error { return q.ScrubIntentsParams(ctx, rowIDs(rows)) }},
		{"投遞紀錄的送出文字", func(q *store.Queries, after uuid.UUID) ([]ownedRow, error) {
			rows, err := q.LockRecipientDeliveryText(ctx, store.LockRecipientDeliveryTextParams{AfterID: after, AccountID: a.AccountID, Audience: audience, StoreID: ids.UUIDPtr(storeID), MaxRows: batchSize})
			list := make([]ownedRow, len(rows))
			for i, r := range rows {
				list[i] = ownedRow{id: r.ID, stores: optionalStore(r.StoreID)}
			}
			return list, err
		}, func(q *store.Queries, rows []ownedRow) error { return q.ScrubDeliveriesText(ctx, rowIDs(rows)) }},
		{"收件匣列", func(q *store.Queries, after uuid.UUID) ([]ownedRow, error) {
			rows, err := q.LockRecipientInboxItems(ctx, store.LockRecipientInboxItemsParams{AfterID: after, AccountID: a.AccountID, Audience: audience, StoreID: ids.UUIDPtr(storeID), MaxRows: batchSize})
			list := make([]ownedRow, len(rows))
			for i, r := range rows {
				list[i] = ownedRow{id: r.ID, stores: optionalStore(r.StoreID), keepsLink: r.KeepsLink}
			}
			return list, err
		}, func(q *store.Queries, rows []ownedRow) error {
			var keep, drop []ownedRow
			for _, r := range rows {
				if r.keepsLink {
					keep = append(keep, r)
				} else {
					drop = append(drop, r)
				}
			}
			if len(keep) > 0 {
				if err := q.BlankInboxItemsByID(ctx, rowIDs(keep)); err != nil {
					return err
				}
			}
			_, err := q.DeleteInboxItemsByID(ctx, rowIDs(drop))
			return err
		}},
	}
	for _, step := range steps {
		_, err := retention.Drain(ctx, s.d.DB, s.gate, recipientHolds, batchSize,
			func(ctx context.Context, after uuid.UUID) ([]ownedRow, error) {
				rows, err := step.lock(store.New(s.d.DB.Conn(ctx)), after)
				if err != nil {
					return nil, err
				}
				scoped := make([]ownedRow, len(rows))
				for i, r := range rows {
					scoped[i] = ownedRow{id: r.id, keepsLink: r.keepsLink, accounts: append([]ids.AccountID{a.AccountID}, r.accounts...), stores: append(slices.Clone(scopeStores), r.stores...)}
				}
				return scoped, nil
			},
			func(r ownedRow) uuid.UUID { return r.id },
			func(ctx context.Context, free, _ []ownedRow) (int64, error) {
				if len(free) == 0 {
					return 0, nil
				}
				return int64(len(free)), step.apply(store.New(s.d.DB.Conn(ctx)), free)
			})
		if err != nil {
			return fmt.Errorf("清除%s：%w", step.name, err)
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
		releasable, err := recipientHolds.Releasable(ctx, s.gate, ownedRow{accounts: []ids.AccountID{a.AccountID}})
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

func rowIDs(rows []ownedRow) []uuid.UUID {
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.id
	}
	return ids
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
