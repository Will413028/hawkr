package purge

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type SuspendedTokensArgs struct {
	AccountID    ids.AccountID `json:"account_id"`
	SuspensionID uuid.UUID     `json:"suspension_id"`
	SuspendedAt  time.Time     `json:"suspended_at"`
}

func (SuspendedTokensArgs) Kind() string { return "notification.purge_suspended_tokens" }

func (SuspendedTokensArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(10) }

func (s *Service) SuspendedTokens(ctx context.Context, a SuspendedTokensArgs) error {
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		deleted, err := s.d.Accounts.ShareLockAccount(ctx, a.AccountID)
		if apperr.KindOf(err) == apperr.KindNotFound || deleted {
			return nil
		}
		if err != nil {
			return err
		}
		account, err := s.d.Accounts.Account(ctx, a.AccountID)
		if err != nil {
			return err
		}
		q := store.New(s.d.DB.Conn(ctx))
		if account.Suspended {
			_, err = q.DeleteDeviceTokensByAccount(ctx, a.AccountID)
		} else {
			_, err = q.DeleteDeviceTokensRegisteredBy(ctx, store.DeleteDeviceTokensRegisteredByParams{AccountID: a.AccountID, RegisteredBy: a.SuspendedAt})
		}
		return err
	})
	if err != nil {
		return fmt.Errorf("清除停權帳號的裝置 token：%w", err)
	}
	return nil
}

type suspendedTokensWorker struct {
	river.WorkerDefaults[SuspendedTokensArgs]
	svc *Service
}

func (w *suspendedTokensWorker) Work(ctx context.Context, job *river.Job[SuspendedTokensArgs]) error {
	return w.svc.SuspendedTokens(ctx, job.Args)
}

func (w *suspendedTokensWorker) Timeout(*river.Job[SuspendedTokensArgs]) time.Duration {
	return 5 * time.Minute
}
