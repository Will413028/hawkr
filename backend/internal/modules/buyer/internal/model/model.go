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
	BuyerID, AccountID int64
	Version            int64

	Status                   Status
	DisplayName              string
	Phone, Avatar, City, Job *string
	Gender                   *Gender
	BirthDate                *time.Time
	CreatedAt, UpdatedAt     time.Time
	DeletedAt, PIIClearedAt  *time.Time
}

type UpdateProfileInput struct {
	BuyerID           int64
	ExpectedVersion   int64
	DisplayName       *string
	Phone             *string
	Gender            *Gender
	BirthDate         *time.Time
	City, Job         *string
	AvatarStagedToken *string
}

type Display struct {
	BuyerID             int64
	DisplayName, Avatar *string
	AvatarAssetID       *uuid.UUID
	Deleted             bool
}

type AccountRef struct{ BuyerID, AccountID int64 }

const MaxLiveAccountsPage = 1000

type Address struct {
	AddressID, BuyerID          int64
	Version                     int64
	ReceiverName, ReceiverPhone string
	Postal                      postaladdr.Address
	IsDefault                   bool
	CreatedAt, UpdatedAt        time.Time
}

type AddressInput struct {
	BuyerID, AddressID          int64
	ExpectedVersion             int64
	ReceiverName, ReceiverPhone string
	Postal                      postaladdr.Address
	IsDefault                   bool
}

type Cursor struct {
	Time time.Time
	ID   int64
}

func (c Cursor) Valid() bool { return c.ID > 0 && !c.Time.IsZero() }

type ProductCursor struct {
	Time time.Time
	ID   uuid.UUID
}

func (c ProductCursor) Valid() bool { return c.ID != (uuid.UUID{}) && !c.Time.IsZero() }

type AddressCursor struct {
	Default bool
	Time    time.Time
	ID      int64
}

type AddressListInput struct {
	BuyerID  int64
	PageSize int32
	After    *AddressCursor
}

type AddressPage struct {
	Items []Address
	Next  *AddressCursor
}

type ListInput struct {
	BuyerID  int64
	PageSize int32
	After    *Cursor
}

type Item struct {
	ID   int64
	Time time.Time
}

type Page struct {
	Items []Item
	Next  *Cursor
}

type RestockCursor struct {
	Time time.Time
	ID   uuid.UUID
}

func (c RestockCursor) Valid() bool { return c.ID != (uuid.UUID{}) && !c.Time.IsZero() }

type RestockListInput struct {
	BuyerID  int64
	PageSize int32
	After    *RestockCursor
}

type Restock struct {
	BuyerID   int64
	ProductID uuid.UUID
	SKUID     uuid.UUID
	CreatedAt time.Time
}

type RestockPage struct {
	Items []Restock
	Next  *RestockCursor
}

type ProductListInput struct {
	BuyerID  int64
	PageSize int32
	After    *ProductCursor
}

type ProductItem struct {
	ID   uuid.UUID
	Time time.Time
}

type ProductPage struct {
	Items []ProductItem
	Next  *ProductCursor
}

type SubscribersInput struct {
	StoreID  int64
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
	BuyerID    int64
	ProductID  uuid.UUID
}

type FavoriteRemoved struct {
	OccurredAt time.Time
	EventID    uuid.UUID
	BuyerID    int64
	ProductID  uuid.UUID
}

type SellerFollowed struct {
	OccurredAt       time.Time
	EventID          uuid.UUID
	BuyerID, StoreID int64
}

type ProductViewed struct {
	OccurredAt time.Time
	EventID    uuid.UUID
	BuyerID    int64
	ProductID  uuid.UUID
}

type RestockTargeted struct {
	OccurredAt  time.Time
	EventID     uuid.UUID
	BuyerID     int64
	ProductID   uuid.UUID
	SKUID       uuid.UUID
	ProductName string
	ImageKey    string
}

type FanOutInput struct {
	ProductID   uuid.UUID
	SKUID       uuid.UUID
	Limit       int32
	ProductName string
	ImageKey    string
	OccurredAt  time.Time
}

type BuyerDeleted struct {
	OccurredAt         time.Time
	EventID            uuid.UUID
	BuyerID, AccountID int64
}

type BuyerErasable struct {
	OccurredAt         time.Time
	EventID            uuid.UUID
	BuyerID, AccountID int64
}

type BuyerDeletionRequested struct {
	OccurredAt         time.Time
	EventID            uuid.UUID
	BuyerID, AccountID int64
}

func Error(ctx context.Context, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.ForUser(apperr.KindNotFound, text.BuyerProfileNotFound(uitext.LocaleFrom(ctx)))
	}
	return err
}

func Positive(ids ...int64) error {
	for _, id := range ids {
		if id <= 0 {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "ids must be positive")
		}
	}
	return nil
}

func NonNil(ids ...uuid.UUID) error {
	for _, id := range ids {
		if id == (uuid.UUID{}) {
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

func PageOf(items []Item, size int32) Page {
	page := Page{Items: items}
	if len(items) > int(size) {
		page.Items = items[:size]
		last := page.Items[len(page.Items)-1]
		page.Next = &Cursor{Time: last.Time, ID: last.ID}
	}
	return page
}

const MaxBatchSize = 100

const MaxAddresses = 20

func BatchUUIDs(ids []uuid.UUID) error {
	if len(ids) > MaxBatchSize {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, fmt.Sprintf("a batch accepts at most %d ids", MaxBatchSize))
	}
	return NonNil(ids...)
}

func BatchIDs(ids []int64) error {
	if len(ids) > MaxBatchSize {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, fmt.Sprintf("a batch accepts at most %d ids", MaxBatchSize))
	}
	return Positive(ids...)
}
