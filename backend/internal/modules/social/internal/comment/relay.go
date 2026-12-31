package comment

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
)

func (s *Service) ForRelay(ctx context.Context, id uuid.UUID) (model.Comment, error) {
	q := s.q(ctx)
	row, err := q.GetComment(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Comment{}, commentNotFound(ctx)
	}
	if err != nil {
		return model.Comment{}, fmt.Errorf("social：讀取留言 %s：%w", id, err)
	}
	return s.withStats(ctx, q, model.Caller{}, visibleComment(row.SocialComment, row.PostStoreID))
}
