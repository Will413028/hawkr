package home

import (
	"context"
	"uuid"
)

type Collections interface {
	CollectionExists(ctx context.Context, id uuid.UUID) (bool, error)
}

type LayoutInputError struct {
	Index   int
	Field   string
	Message string
}

func (e *LayoutInputError) Error() string { return e.Message }
