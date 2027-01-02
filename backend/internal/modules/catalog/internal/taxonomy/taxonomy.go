package taxonomy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Deps struct{ DB *db.DB }

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func (s *Service) List(ctx context.Context) ([]model.Category, error) {
	rows, err := s.q(ctx).ListCategories(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]model.Category, 0, len(rows))
	for _, r := range rows {
		c, err := convert(r.ID, r.ParentID, r.Name, r.ShopifyTaxonomyID, r.Position)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func (s *Service) RequireLeaf(ctx context.Context, id ids.CategoryID) (bool, error) {
	return s.q(ctx).IsLeafCategory(ctx, id)
}

func (s *Service) Get(ctx context.Context, id ids.CategoryID) (model.Category, bool, error) {
	r, err := s.q(ctx).GetCategory(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Category{}, false, nil
	}
	if err != nil {
		return model.Category{}, false, err
	}
	c, err := convert(r.ID, r.ParentID, r.Name, r.ShopifyTaxonomyID, r.Position)
	return c, err == nil, err
}

func convert(id ids.CategoryID, parent *ids.CategoryID, name []byte, shopify *string, pos int32) (model.Category, error) {
	var n struct {
		ZhTW string `json:"zh-TW"`
		En   string `json:"en"`
	}
	if err := json.Unmarshal(name, &n); err != nil {
		return model.Category{}, fmt.Errorf("catalog: category %s name: %w", id, err)
	}
	c := model.Category{ID: id, ParentID: parent, NameZhTW: n.ZhTW, NameEn: n.En, Position: pos}
	if shopify != nil {
		c.ShopifyTaxonomyID = *shopify
	}
	return c, nil
}
