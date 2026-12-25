package style

import (
	"context"
	"fmt"
	"slices"

	"github.com/Will413028/hawkr/backend/internal/modules/imageai/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Service struct{ db *db.DB }

func New(d *db.DB) *Service { return &Service{db: d} }

func (s *Service) List(ctx context.Context, category model.StyleCategory) (model.StyleList, error) {
	if !slices.Contains([]model.StyleCategory{model.CategoryProduct, model.CategoryPost}, category) {
		return model.StyleList{}, apperr.ForUser(apperr.KindInvalidInput, text.StyleCategoryInvalid(uitext.LocaleFrom(ctx))).On("Category")
	}
	rows, err := store.New(s.db.Conn(ctx)).ListEnabledStyles(ctx, string(category))
	if err != nil {
		return model.StyleList{}, fmt.Errorf("style：讀 %s 的風格：%w", category, err)
	}
	var out model.StyleList
	haveDefault := false
	for _, r := range rows {
		if r.IsDefault {
			out.DefaultPrompt, haveDefault = r.Prompt, true
			continue
		}
		out.Styles = append(out.Styles, model.Style{
			ID: r.ID, Name: r.Name, Label: r.Label, Prompt: r.Prompt, ThumbnailKey: r.ThumbnailKey, DisplayOrder: r.DisplayOrder,
		})
	}
	if !haveDefault {
		return model.StyleList{}, fmt.Errorf("style：用途 %s 沒有啟用中的預設風格（schema 不變量被破壞）", category)
	}
	return out, nil
}
