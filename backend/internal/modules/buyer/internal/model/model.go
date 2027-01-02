package model

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Status string

const (
	Active Status = "ACTIVE"

	PendingDeletion Status = "PENDING_DELETION"

	Closed Status = "CLOSED"
)

type Gender string

const (
	Male Gender = "MALE"

	Female Gender = "FEMALE"

	Other Gender = "OTHER"
)

func StatusValues() []Status { return []Status{Active, PendingDeletion, Closed} }

func GenderValues() []Gender { return []Gender{Male, Female, Other} }

type Profile struct {
	BuyerID   ids.BuyerID
	AccountID ids.AccountID
	Version   int64

	Status                   Status
	DisplayName              string
	Phone, Avatar, City, Job *string
	Gender                   *Gender
	BirthDate                *time.Time
	CreatedAt, UpdatedAt     time.Time
	DeletedAt, PIIClearedAt  *time.Time
}

type UpdateProfileInput struct {
	BuyerID           ids.BuyerID
	ExpectedVersion   int64
	DisplayName       *string
	Phone             *string
	Gender            *Gender
	BirthDate         *time.Time
	City, Job         *string
	AvatarStagedToken *string
}

type Display struct {
	BuyerID             ids.BuyerID
	DisplayName, Avatar *string
	AvatarAssetID       *ids.AssetID
	Deleted             bool
}

type AccountRef struct {
	BuyerID   ids.BuyerID
	AccountID ids.AccountID
}

type Reference struct {
	BuyerID     ids.BuyerID
	AccountID   ids.AccountID
	DisplayName string
}

const MaxLiveAccountsPage = 1000

type Address struct {
	AddressID                   uuid.UUID
	BuyerID                     ids.BuyerID
	Version                     int64
	ReceiverName, ReceiverPhone string
	Postal                      postaladdr.Address
	IsDefault                   bool
	CreatedAt, UpdatedAt        time.Time
}

type AddressInput struct {
	BuyerID                     ids.BuyerID
	AddressID                   uuid.UUID
	ExpectedVersion             int64
	ReceiverName, ReceiverPhone string
	Postal                      postaladdr.Address
	IsDefault                   bool
}

type Cursor struct {
	Time time.Time
	ID   uuid.UUID
}

func (c Cursor) Valid() bool { return c.ID != uuid.Nil() && !c.Time.IsZero() }

type ProductCursor struct {
	Time time.Time
	ID   ids.ProductID
}

func (c ProductCursor) Valid() bool { return !c.ID.IsZero() && !c.Time.IsZero() }

type AddressCursor struct {
	Default bool
	Time    time.Time
	ID      uuid.UUID
}

type AddressListInput struct {
	BuyerID  ids.BuyerID
	PageSize int32
	After    *AddressCursor
}

type AddressPage struct {
	Items []Address
	Next  *AddressCursor
}

type ListInput struct {
	BuyerID  ids.BuyerID
	PageSize int32
	After    *Cursor
}

type Item struct {
	ID   ids.StoreID
	Time time.Time
}

type Page struct {
	Items []Item
	Next  *Cursor
}

type ProductListInput struct {
	BuyerID  ids.BuyerID
	PageSize int32
	After    *ProductCursor
}

type ProductItem struct {
	ID   ids.ProductID
	Time time.Time
}

type ProductPage struct {
	Items []ProductItem
	Next  *ProductCursor
}

type SubscribersInput struct {
	StoreID  ids.StoreID
	PageSize int32
	After    *Cursor
}

type TimeWindow struct{ Start, End time.Time }

type SubscriberStats struct {
	Total int64
	New   []int64
}

const MaxStatsWindows = 4

type AdminStats struct{ Total int64 }

type Entitlement struct {
	PlanCode               string
	MonthlyAnswerLimit     int32
	PeriodStart, PeriodEnd time.Time
}

type FavoriteAdded struct {
	OccurredAt time.Time
	EventID    uuid.UUID
	BuyerID    ids.BuyerID
	ProductID  ids.ProductID
}

type FavoriteRemoved struct {
	OccurredAt time.Time
	EventID    uuid.UUID
	BuyerID    ids.BuyerID
	ProductID  ids.ProductID
}

type SellerFollowed struct {
	OccurredAt time.Time
	EventID    uuid.UUID
	BuyerID    ids.BuyerID
	StoreID    ids.StoreID
}

type BuyerDeleted struct {
	OccurredAt time.Time
	EventID    uuid.UUID
	BuyerID    ids.BuyerID
	AccountID  ids.AccountID
}

type BuyerErasable struct {
	OccurredAt time.Time
	EventID    uuid.UUID
	BuyerID    ids.BuyerID
	AccountID  ids.AccountID
}

type BuyerDeletionRequested struct {
	OccurredAt time.Time
	EventID    uuid.UUID
	BuyerID    ids.BuyerID
	AccountID  ids.AccountID
}

func Error(ctx context.Context, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.ForUser(apperr.KindNotFound, text.BuyerProfileNotFound(uitext.LocaleFrom(ctx)))
	}
	return err
}

func Positive[I comparable](ids ...I) error {
	var zero I
	for _, id := range ids {
		if id == zero {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "ids must be positive")
		}
	}
	return nil
}

func NonNil[I comparable](ids ...I) error {
	var zero I
	for _, id := range ids {
		if id == zero {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "ids are required")
		}
	}
	return nil
}

func ProductPageOf(items []ProductItem, size int32) ProductPage {
	page := ProductPage{Items: items}
	if len(items) > int(size) {
		page.Items = items[:size]
		last := page.Items[len(page.Items)-1]
		page.Next = &ProductCursor{Time: last.Time, ID: last.ID}
	}
	return page
}

type Subscriber struct {
	BuyerID ids.BuyerID
	Time    time.Time
}

type SubscriberPage struct {
	Items []Subscriber
	Next  *Cursor
}

func SubscriberPageOf(items []Subscriber, size int32) SubscriberPage {
	page := SubscriberPage{Items: items}
	if len(items) > int(size) {
		page.Items = items[:size]
		last := page.Items[len(page.Items)-1]
		page.Next = &Cursor{Time: last.Time, ID: last.BuyerID.UUID()}
	}
	return page
}

func PageOf(items []Item, size int32) Page {
	page := Page{Items: items}
	if len(items) > int(size) {
		page.Items = items[:size]
		last := page.Items[len(page.Items)-1]
		page.Next = &Cursor{Time: last.Time, ID: last.ID.UUID()}
	}
	return page
}

const MaxBatchSize = 100

const MaxAddresses = 20

func BatchUUIDs(productIDs []ids.ProductID) error {
	if len(productIDs) > MaxBatchSize {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, fmt.Sprintf("a batch accepts at most %d ids", MaxBatchSize))
	}
	return NonNil(productIDs...)
}

func BatchIDs[I comparable](ids []I) error {
	if len(ids) > MaxBatchSize {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, fmt.Sprintf("a batch accepts at most %d ids", MaxBatchSize))
	}
	return Positive(ids...)
}
