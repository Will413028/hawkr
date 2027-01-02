package home

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Collections interface {
	CollectionExists(ctx context.Context, id ids.CollectionID) (bool, error)
}

type LayoutProblem string

const (
	LayoutTooManyBlocks        LayoutProblem = "too_many_blocks"
	LayoutKindInvalid          LayoutProblem = "kind_invalid"
	LayoutCollectionRequired   LayoutProblem = "collection_required"
	LayoutCollectionNotFound   LayoutProblem = "collection_not_found"
	LayoutCollectionNotAllowed LayoutProblem = "collection_not_allowed"
	LayoutTitleRequired        LayoutProblem = "title_required"
	LayoutTextTooLong          LayoutProblem = "text_too_long"
)

type LayoutInputError struct {
	Index   int
	Field   string
	Problem LayoutProblem
}

func (e *LayoutInputError) Error() string {
	return "discovery: invalid home layout field " + e.Field + ": " + string(e.Problem)
}
