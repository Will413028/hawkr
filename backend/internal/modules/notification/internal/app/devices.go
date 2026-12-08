package app

import (
	"context"
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type App string

const (
	AppBuyer  App = "BUYER"
	AppSeller App = "SELLER"
)

const MaxTokenLen = 4096

func validToken(token string) bool { return token != "" && len(token) <= MaxTokenLen }

func (a App) valid() bool { return a == AppBuyer || a == AppSeller }

func (s *Service) lockAccount(ctx context.Context, accountID int64) error {
	deleted, err := s.d.Accounts.ShareLockAccount(ctx, accountID)
	if err != nil {
		return fmt.Errorf("鎖定帳號：%w", err)
	}
	if deleted {
		return fmt.Errorf("帳號 %d 已刪除", accountID)
	}
	return nil
}

func (s *Service) RegisterDeviceToken(ctx context.Context, accountID int64, app App, token string) error {
	l := uitext.LocaleFrom(ctx)
	switch {
	case !validToken(token):
		return apperr.InvalidInputOn([]string{"Token"}, "%s", text.DeviceTokenInvalid(l))
	case !app.valid():
		return apperr.InvalidInputOn([]string{"App"}, "%s", text.DeviceAppInvalid(l))
	}
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if requested, ok := uitext.RequestedLocale(ctx); ok {
			if _, err := s.d.Accounts.SetPreferredLocale(ctx, accountID, requested); err != nil {
				return fmt.Errorf("記錄帳號語系：%w", err)
			}
		}
		if err := s.lockAccount(ctx, accountID); err != nil {
			return err
		}
		return store.New(s.d.DB.Conn(ctx)).UpsertDeviceToken(ctx, store.UpsertDeviceTokenParams{Token: token, AccountID: accountID, App: string(app), Now: s.d.Now()})
	})
	if err != nil {
		return fmt.Errorf("註冊裝置 token：%w", err)
	}
	return nil
}

func (s *Service) DeleteDeviceToken(ctx context.Context, accountID int64, token string) error {
	if !validToken(token) {
		return apperr.InvalidInputOn([]string{"Token"}, "%s", text.DeviceTokenInvalid(uitext.LocaleFrom(ctx)))
	}
	if err := store.New(s.d.DB.Conn(ctx)).DeleteDeviceToken(ctx, store.DeleteDeviceTokenParams{Token: token, AccountID: accountID}); err != nil {
		return fmt.Errorf("刪除裝置 token：%w", err)
	}
	return nil
}
