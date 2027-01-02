package app

import (
	"context"
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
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

func (s *Service) lockAccount(ctx context.Context, accountID ids.AccountID) error {
	deleted, err := s.d.Accounts.ShareLockAccount(ctx, accountID)
	if err != nil {
		return fmt.Errorf("鎖定帳號：%w", err)
	}
	if deleted {
		return fmt.Errorf("帳號 %s 已刪除", accountID)
	}
	return nil
}

func (s *Service) refuseSuspended(ctx context.Context, accountID ids.AccountID) error {
	account, err := s.d.Accounts.Account(ctx, accountID)
	if err != nil {
		return fmt.Errorf("讀取帳號：%w", err)
	}
	if account.Suspended {
		return apperr.DeveloperOnly(apperr.KindPermissionDenied, "the account is suspended and cannot perform this action").WithReason(apperr.ReasonAccountSuspended)
	}
	return nil
}

func (s *Service) RegisterDeviceToken(ctx context.Context, accountID ids.AccountID, app App, token string) error {
	l := uitext.LocaleFrom(ctx)
	switch {
	case !validToken(token):
		return apperr.ForUser(apperr.KindInvalidInput, text.DeviceTokenInvalid(l)).On("Token")
	case !app.valid():
		return apperr.ForUser(apperr.KindInvalidInput, text.DeviceAppInvalid(l)).On("App")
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
		if err := s.refuseSuspended(ctx, accountID); err != nil {
			return err
		}
		return store.New(s.d.DB.Conn(ctx)).UpsertDeviceToken(ctx, store.UpsertDeviceTokenParams{Token: token, AccountID: accountID, App: string(app), Now: s.d.Now()})
	})
	if err != nil {
		return fmt.Errorf("註冊裝置 token：%w", err)
	}
	return nil
}

func (s *Service) DeleteDeviceToken(ctx context.Context, accountID ids.AccountID, token string) error {
	if !validToken(token) {
		return apperr.ForUser(apperr.KindInvalidInput, text.DeviceTokenInvalid(uitext.LocaleFrom(ctx))).On("Token")
	}
	if err := store.New(s.d.DB.Conn(ctx)).DeleteDeviceToken(ctx, store.DeleteDeviceTokenParams{Token: token, AccountID: accountID}); err != nil {
		return fmt.Errorf("刪除裝置 token：%w", err)
	}
	return nil
}
