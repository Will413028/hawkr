package address

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/phone"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
)

type Deps struct {
	DB  *db.DB
	Now func() time.Time
}

type Service struct {
	deps Deps
}

func New(deps Deps) *Service { return &Service{deps: deps} }

func Validate(input *model.AddressInput) error {
	input.ReceiverName = strings.TrimSpace(input.ReceiverName)
	if n := utf8.RuneCountInString(input.ReceiverName); n < 1 || n > 100 {
		return apperr.InvalidInputOn([]string{"ReceiverName"}, "收件人姓名長度必須為 1 到 100 個字")
	}
	input.ReceiverPhone = phone.NormalizeToLocal(input.ReceiverPhone)
	if !phone.Valid(input.ReceiverPhone) {
		return apperr.InvalidInputOn([]string{"ReceiverPhone"}, "收件人電話不合法")
	}
	postal, err := postaladdr.Normalize(input.Postal, postaladdr.ForShipping(), "address.postal_address")
	if err != nil {
		return err
	}
	input.Postal = postal
	return nil
}

func postalOf(row store.BuyerShippingAddress) postaladdr.Address {
	lines := []string{row.AddressLine1}
	if row.AddressLine2 != nil {
		lines = append(lines, *row.AddressLine2)
	}
	return postaladdr.Address{
		RegionCode:         row.RegionCode,
		PostalCode:         row.PostalCode,
		AdministrativeArea: row.AdministrativeArea,
		Locality:           row.Locality,
		Lines:              lines,
	}
}

func samePostal(a, b postaladdr.Address) bool {
	return a.RegionCode == b.RegionCode && a.PostalCode == b.PostalCode &&
		a.AdministrativeArea == b.AdministrativeArea && a.Locality == b.Locality &&
		slices.Equal(a.Lines, b.Lines)
}

func lineTwo(lines []string) *string {
	if len(lines) < 2 {
		return nil
	}
	return &lines[1]
}

func toAddress(addressRow store.BuyerShippingAddress) model.Address {
	return model.Address{
		AddressID:     addressRow.AddressID,
		BuyerID:       addressRow.BuyerID,
		Version:       addressRow.Version,
		ReceiverName:  addressRow.ReceiverName,
		ReceiverPhone: addressRow.ReceiverPhone,
		Postal:        postalOf(addressRow),
		IsDefault:     addressRow.IsDefault,
		CreatedAt:     addressRow.CreatedAt,
		UpdatedAt:     addressRow.UpdatedAt,
	}
}

func (service *Service) List(ctx context.Context, buyerID int64) ([]model.Address, error) {
	if err := model.Positive(buyerID); err != nil {
		return nil, err
	}
	rows, err := store.New(service.deps.DB.Conn(ctx)).AllAddresses(ctx, buyerID)
	if err != nil {
		return nil, err
	}
	result := make([]model.Address, 0, len(rows))
	for _, addressRow := range rows {
		result = append(result, toAddress(addressRow))
	}
	return result, err
}

func (service *Service) Default(ctx context.Context, buyerID int64) (model.Address, bool, error) {
	addresses, err := service.List(ctx, buyerID)
	if err != nil {
		return model.Address{}, false, err
	}
	for _, address := range addresses {
		if address.IsDefault {
			return address, true, nil
		}
	}
	return model.Address{}, false, nil
}

func (service *Service) Page(ctx context.Context, input model.AddressListInput) (model.AddressPage, error) {
	if err := model.Positive(input.BuyerID); err != nil {
		return model.AddressPage{}, err
	}
	pageSize, err := pagination.PageSize(input.PageSize, model.MaxAddresses, 100)
	if err != nil {
		return model.AddressPage{}, err
	}
	params := store.AddressesParams{BuyerID: input.BuyerID, PageLimit: pageSize + 1}
	if input.After != nil {
		params.HasCursor = true
		params.CursorDefault = input.After.Default
		params.CursorTime = input.After.Time
		params.CursorID = input.After.ID
	}
	rows, err := store.New(service.deps.DB.Conn(ctx)).Addresses(ctx, params)
	if err != nil {
		return model.AddressPage{}, err
	}
	page := model.AddressPage{Items: make([]model.Address, 0, min(len(rows), int(pageSize)))}
	for _, row := range rows[:min(len(rows), int(pageSize))] {
		page.Items = append(page.Items, toAddress(row))
	}
	if len(rows) > int(pageSize) {
		last := page.Items[len(page.Items)-1]
		page.Next = &model.AddressCursor{Default: last.IsDefault, Time: last.UpdatedAt, ID: last.AddressID}
	}
	return page, nil
}

func (service *Service) Get(ctx context.Context, buyerID, addressID int64) (model.Address, error) {
	if err := model.Positive(buyerID, addressID); err != nil {
		return model.Address{}, err
	}
	addressRow, err := store.New(service.deps.DB.Conn(ctx)).Address(ctx, store.AddressParams{BuyerID: buyerID, AddressID: addressID})
	if err != nil {
		return model.Address{}, addressError(err)
	}
	return toAddress(addressRow), nil
}

func (service *Service) Add(ctx context.Context, input model.AddressInput) (model.Address, error) {
	if err := model.Positive(input.BuyerID); err != nil {
		return model.Address{}, err
	}
	if err := Validate(&input); err != nil {
		return model.Address{}, err
	}
	var result store.BuyerShippingAddress
	err := service.deps.DB.InTx(ctx, func(ctx context.Context) error {
		queries := store.New(service.deps.DB.Conn(ctx))
		if _, err := stint.Require(ctx, queries, input.BuyerID, false); err != nil {
			return err
		}
		rows, err := queries.AllAddresses(ctx, input.BuyerID)
		if err != nil {
			return err
		}
		if len(rows) >= model.MaxAddresses {
			return apperr.FailedPrecondition("收貨地址最多 %d 筆，請先刪除不用的地址", model.MaxAddresses)
		}
		def := input.IsDefault || len(rows) == 0
		if def {
			if err := queries.ClearDefault(ctx, store.ClearDefaultParams{BuyerID: input.BuyerID, UpdatedAt: service.deps.Now().UTC()}); err != nil {
				return err
			}
		}
		result, err = queries.AddAddress(ctx, store.AddAddressParams{
			BuyerID:            input.BuyerID,
			ReceiverName:       input.ReceiverName,
			ReceiverPhone:      input.ReceiverPhone,
			RegionCode:         input.Postal.RegionCode,
			PostalCode:         input.Postal.PostalCode,
			AdministrativeArea: input.Postal.AdministrativeArea,
			Locality:           input.Postal.Locality,
			AddressLine1:       input.Postal.Lines[0],
			AddressLine2:       lineTwo(input.Postal.Lines),
			IsDefault:          def,
			CreatedAt:          service.deps.Now().UTC(),
		})
		return err
	})
	if err != nil {
		return model.Address{}, addressError(err)
	}
	return toAddress(result), nil
}

func (service *Service) Update(ctx context.Context, input model.AddressInput) (model.Address, error) {
	if err := model.Positive(input.BuyerID, input.AddressID); err != nil {
		return model.Address{}, err
	}
	if input.ExpectedVersion <= 0 {
		return model.Address{}, apperr.InvalidInputOn([]string{"ExpectedVersion"}, "必須提供讀取時的版本")
	}
	if err := Validate(&input); err != nil {
		return model.Address{}, err
	}
	var result store.BuyerShippingAddress
	err := service.deps.DB.InTx(ctx, func(ctx context.Context) error {
		queries := store.New(service.deps.DB.Conn(ctx))
		if _, err := stint.Require(ctx, queries, input.BuyerID, false); err != nil {
			return err
		}
		old, err := queries.Address(ctx, store.AddressParams{BuyerID: input.BuyerID, AddressID: input.AddressID})
		if err != nil {
			return addressError(err)
		}
		if old.Version != input.ExpectedVersion {
			return apperr.VersionConflict("the address was modified")
		}
		def := input.IsDefault || old.IsDefault
		changed := old.ReceiverName != input.ReceiverName ||
			old.ReceiverPhone != input.ReceiverPhone ||
			!samePostal(postalOf(old), input.Postal) ||
			old.IsDefault != def
		if !changed {
			result = old
			return nil
		}
		if def && !old.IsDefault {
			if err := queries.ClearDefault(ctx, store.ClearDefaultParams{BuyerID: input.BuyerID, AddressID: input.AddressID, UpdatedAt: service.deps.Now().UTC()}); err != nil {
				return err
			}
		}
		result, err = queries.UpdateAddress(ctx, store.UpdateAddressParams{
			BuyerID:            input.BuyerID,
			AddressID:          input.AddressID,
			ReceiverName:       input.ReceiverName,
			ReceiverPhone:      input.ReceiverPhone,
			RegionCode:         input.Postal.RegionCode,
			PostalCode:         input.Postal.PostalCode,
			AdministrativeArea: input.Postal.AdministrativeArea,
			Locality:           input.Postal.Locality,
			AddressLine1:       input.Postal.Lines[0],
			AddressLine2:       lineTwo(input.Postal.Lines),
			IsDefault:          def,
			UpdatedAt:          service.deps.Now().UTC(),
			Version:            input.ExpectedVersion,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.VersionConflict("the address was modified")
		}
		return err
	})
	if err != nil {
		return model.Address{}, addressError(err)
	}
	return toAddress(result), nil
}

func (service *Service) Delete(ctx context.Context, buyerID, addressID, expectedVersion int64) error {
	if err := model.Positive(buyerID, addressID); err != nil {
		return err
	}
	return service.deps.DB.InTx(ctx, func(ctx context.Context) error {
		queries := store.New(service.deps.DB.Conn(ctx))
		if _, err := stint.Require(ctx, queries, buyerID, false); err != nil {
			return err
		}
		_, err := queries.Address(ctx, store.AddressParams{BuyerID: buyerID, AddressID: addressID})
		if err != nil {
			return addressError(err)
		}
		if _, err := queries.DeleteAddress(ctx, store.DeleteAddressParams{BuyerID: buyerID, AddressID: addressID, CheckVersion: expectedVersion != 0, ExpectedVersion: expectedVersion}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.VersionConflict("the address was modified")
			}
			return err
		}
		return queries.PromoteDefault(ctx, store.PromoteDefaultParams{BuyerID: buyerID, UpdatedAt: service.deps.Now().UTC()})
	})
}

func addressError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.NotFound("找不到地址")
	}
	return err
}
