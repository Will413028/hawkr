package views

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/platform/viewerkey"
)

const (
	RetainedDays       = 16
	purgeBatch   int32 = 1000
)

type Visitor struct {
	AccountID  ids.AccountID
	IP         string
	UserAgent  string
	OwnStoreID ids.StoreID
}

type Deps struct {
	DB      *db.DB
	Viewers *viewerkey.Store
	Now     func() time.Time
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func (s *Service) Record(ctx context.Context, productID uuid.UUID, v Visitor) error {
	if productID == (uuid.UUID{}) {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "product ID is required")
	}
	if (v.AccountID.IsZero() && v.IP == "") || viewerkey.DeclaredBot(v.UserAgent) {
		return nil
	}
	key, err := s.d.Viewers.Key(ctx, viewerkey.PurposeProductView, productID.String(), viewerkey.Visitor{AccountID: v.AccountID, IP: v.IP, UserAgent: v.UserAgent})
	if err != nil {
		return err
	}
	if _, err := s.q(ctx).InsertProductView(ctx, store.InsertProductViewParams{
		ViewDay: key.Day, ViewerKey: key.Sum, ProductID: productID, OwnStoreID: v.OwnStoreID.UUID(), At: s.d.Now().UTC(),
	}); err != nil {
		return fmt.Errorf("catalog：記錄商品瀏覽：%w", err)
	}
	return nil
}

func (s *Service) Between(ctx context.Context, storeID ids.StoreID, start, end time.Time) (int64, error) {
	if storeID.IsZero() {
		return 0, apperr.DeveloperOnly(apperr.KindInvalidInput, "store ID must be positive")
	}
	for _, t := range []time.Time{start, end} {
		if !t.Equal(twtime.Midnight(t)) {
			return 0, apperr.DeveloperOnly(apperr.KindInvalidInput, "period bounds must be 00:00 Asia/Taipei: "+t.Format(time.RFC3339Nano))
		}
	}
	if !start.Before(end) {
		return 0, apperr.ForUser(apperr.KindInvalidInput, text.ViewsPeriodStartNotBeforeEnd(uitext.LocaleFrom(ctx)))
	}
	n, err := s.q(ctx).CountProductViews(ctx, store.CountProductViewsParams{StoreID: storeID, FirstDay: twtime.Day(start), EndDay: twtime.Day(end)})
	if err != nil {
		return 0, fmt.Errorf("catalog：計算商品瀏覽：%w", err)
	}
	return n, nil
}

func (s *Service) Purge(ctx context.Context) (int, error) {
	cutoff := twtime.Day(s.d.Now()).AddDate(0, 0, 1-RetainedDays)
	total := 0
	for {
		n, err := s.q(ctx).PurgeProductViews(ctx, store.PurgeProductViewsParams{Cutoff: cutoff, MaxRows: purgeBatch})
		if err != nil {
			return total, fmt.Errorf("catalog：清除過期的商品瀏覽：%w", err)
		}
		total += int(n)
		if n < int64(purgeBatch) {
			return total, nil
		}
	}
}
