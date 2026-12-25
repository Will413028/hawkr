package catalog

import (
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
)

type cursor struct {
	Key int64     `json:"k"`
	ID  uuid.UUID `json:"i"`
}

func (c cursor) Valid() bool { return c.ID != (uuid.UUID{}) }

func decodeCursor(scope, token string) (*catalog.ListCursor, error) {
	c, err := rpc.ValidCursor[cursor](scope, token)
	if err != nil || c == nil {
		return nil, err
	}
	return &catalog.ListCursor{Key: c.Key, ID: c.ID}, nil
}

func nextToken(scope string, next *catalog.ListCursor) string {
	if next == nil {
		return ""
	}
	return rpc.TokenFor(scope, cursor{Key: next.Key, ID: next.ID})
}

func checkPageSize(n int32) error {
	if n < 0 {
		return rpc.DeveloperFieldError("page_size", "page_size must not be negative")
	}
	return nil
}

func checkMaxResults(n int32) error {
	if n < 0 {
		return rpc.DeveloperFieldError("max_results", "max_results must not be negative")
	}
	return nil
}

func DecodeCursor(scope, token string) (*catalog.ListCursor, error) {
	return decodeCursor(scope, token)
}

func NextToken(scope string, next *catalog.ListCursor) string { return nextToken(scope, next) }

type collectionCursor struct {
	Version int64     `json:"v"`
	Key     int64     `json:"k"`
	ID      uuid.UUID `json:"i"`
}

func (c collectionCursor) Valid() bool { return c.Version > 0 && c.ID != (uuid.UUID{}) }

func decodeCollectionCursor(scope, token string) (*catalog.CollectionCursor, error) {
	c, err := rpc.ValidCursor[collectionCursor](scope, token)
	if err != nil || c == nil {
		return nil, err
	}
	return &catalog.CollectionCursor{Version: c.Version, After: catalog.ListCursor{Key: c.Key, ID: c.ID}}, nil
}

func collectionToken(scope string, version int64, next *catalog.ListCursor) string {
	if next == nil {
		return ""
	}
	return rpc.TokenFor(scope, collectionCursor{Version: version, Key: next.Key, ID: next.ID})
}
