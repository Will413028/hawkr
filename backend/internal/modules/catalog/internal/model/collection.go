package model

import (
	"errors"
	"time"
	"uuid"
)

type CollectionKind string

const (
	CollectionRule   CollectionKind = "RULE"
	CollectionManual CollectionKind = "MANUAL"
)

func (k CollectionKind) Valid() bool { return k == CollectionRule || k == CollectionManual }

const (
	MaxCollectionNameRunes   = 100
	MaxCollectionProducts    = 100
	MaxCollectionCategoryIDs = 20
	MaxCollectionHashtags    = 10
	MaxCollectionStoreIDs    = 50
)

var (
	ErrCollectionNotFound        = errors.New("catalog: collection not found")
	ErrCollectionVersionConflict = errors.New("catalog: collection version conflict")
	ErrCollectionCursorStale     = errors.New("catalog: collection changed since the page token was issued")
)

type CollectionInput struct {
	Kind       CollectionKind
	Name       string
	Filter     PublicFilter
	Sort       ProductSort
	ProductIDs []uuid.UUID
}

type Collection struct {
	ID         uuid.UUID
	Kind       CollectionKind
	Name       string
	Filter     PublicFilter
	Sort       ProductSort
	ProductIDs []uuid.UUID
	Version    int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type CollectionPage struct {
	Items []Collection
	Next  *ListCursor
}

type CollectionCursor struct {
	Version int64
	After   ListCursor
}
