package purge

import (
	"context"
	"fmt"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type RecipientArgs struct {
	AccountID int64  `json:"account_id"`
	Audience  string `json:"audience,omitempty"`
	StoreID   int64  `json:"store_id,omitempty"`
}

func (RecipientArgs) Kind() string { return "notification.purge_recipient" }

func (RecipientArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(10) }

func (a RecipientArgs) validate() error {
	switch {
	case a.AccountID <= 0:
		return fmt.Errorf("清除範圍的帳號 %d 不合法", a.AccountID)
	case a.Audience != "" && a.Audience != string(model.AudienceBuyer) && a.Audience != string(model.AudienceStore):
		return fmt.Errorf("清除範圍的受眾 %q 不合法", a.Audience)
	case a.StoreID < 0, a.StoreID > 0 && a.Audience != string(model.AudienceStore):
		return fmt.Errorf("清除範圍的店 %d 只能搭配 STORE 受眾", a.StoreID)
	}
	return nil
}

func (a RecipientArgs) scope() (audience *string, storeID *int64) {
	if a.Audience != "" {
		audience = &a.Audience
	}
	if a.StoreID > 0 {
		storeID = &a.StoreID
	}
	return audience, storeID
}

func (s *Service) Recipient(ctx context.Context, a RecipientArgs) error {
	if err := a.validate(); err != nil {
		return err
	}
	audience, storeID := a.scope()
	steps := []struct {
		name string
		run  func(q *store.Queries) (int64, error)
	}{
		{"意圖參數", func(q *store.Queries) (int64, error) {
			return q.ScrubRecipientIntentParams(ctx, store.ScrubRecipientIntentParamsParams{AccountID: a.AccountID, Audience: audience, StoreID: storeID, MaxRows: batchSize})
		}},
		{"投遞紀錄的送出文字", func(q *store.Queries) (int64, error) {
			return q.ScrubRecipientDeliveryText(ctx, store.ScrubRecipientDeliveryTextParams{AccountID: a.AccountID, Audience: audience, StoreID: storeID, MaxRows: batchSize})
		}},
		{"收件匣", func(q *store.Queries) (int64, error) {
			return q.DeleteRecipientInboxItems(ctx, store.DeleteRecipientInboxItemsParams{AccountID: a.AccountID, Audience: audience, StoreID: storeID, MaxRows: batchSize})
		}},
	}
	for _, step := range steps {
		if _, err := s.batches(ctx, step.run); err != nil {
			return fmt.Errorf("清除%s：%w", step.name, err)
		}
	}
	if a.StoreID > 0 {
		return nil
	}
	err := store.New(s.d.DB.Conn(ctx)).DeleteAccountPreferenceOverrides(ctx, store.DeleteAccountPreferenceOverridesParams{AccountID: a.AccountID, Audience: audience})
	if err != nil {
		return fmt.Errorf("清除偏好：%w", err)
	}
	return nil
}

type recipientWorker struct {
	river.WorkerDefaults[RecipientArgs]
	svc *Service
}

func (w *recipientWorker) Work(ctx context.Context, job *river.Job[RecipientArgs]) error {
	return w.svc.Recipient(ctx, job.Args)
}

func (w *recipientWorker) Timeout(*river.Job[RecipientArgs]) time.Duration { return 5 * time.Minute }
