package admin

import (
	"context"
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/Will413028/hawkr/backend/internal/modules/imageai/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
)

func (s *Service) ListStyles(ctx context.Context, category *model.StyleCategory) ([]model.AdminStyle, error) {
	filter := ""
	if category != nil {
		if !validCategory(*category) {
			return nil, apperr.ForUser(apperr.KindInvalidInput, text.StyleCategoryInvalid(loc(ctx))).On("Category")
		}
		filter = string(*category)
	}
	rows, err := s.d.Q(ctx).ListStylesForAdmin(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("admin：列出風格：%w", err)
	}
	out := make([]model.AdminStyle, len(rows))
	for i, r := range rows {
		out[i] = toStyle(r)
	}
	return out, nil
}

func (s *Service) Style(ctx context.Context, id ids.ImageStyleID) (model.AdminStyle, error) {
	row, err := s.d.Q(ctx).GetStyle(ctx, id)
	if notFound(err) {
		return model.AdminStyle{}, styleNotFound(ctx)
	}
	if err != nil {
		return model.AdminStyle{}, fmt.Errorf("admin：讀取風格 %s：%w", id, err)
	}
	return toStyle(row), nil
}

func validateText(ctx context.Context, label, prompt string) (string, string, error) {
	l := loc(ctx)
	label = trimtext.Trim(label)
	if label == "" {
		return "", "", apperr.ForUser(apperr.KindInvalidInput, text.AdminStyleLabelRequired(l)).On("Label")
	}
	prompt = trimtext.Trim(prompt)
	if n := utf8.RuneCountInString(prompt); n == 0 || n > model.MaxPromptRunes {
		return "", "", apperr.ForUser(apperr.KindInvalidInput, text.TransformPromptLength(l, text.TransformPromptLengthArgs{Max: model.MaxPromptRunes})).On("Prompt")
	}
	return label, prompt, nil
}

func (s *Service) CreateStyle(ctx context.Context, in model.CreateStyleInput) (model.AdminStyle, error) {
	l := loc(ctx)
	if !validCategory(in.Category) {
		return model.AdminStyle{}, apperr.ForUser(apperr.KindInvalidInput, text.StyleCategoryInvalid(l)).On("Category")
	}
	name := trimtext.Trim(in.Name)
	if name == "" {
		return model.AdminStyle{}, apperr.ForUser(apperr.KindInvalidInput, text.AdminStyleNameRequired(l)).On("Name")
	}
	label, prompt, err := validateText(ctx, in.Label, in.Prompt)
	if err != nil {
		return model.AdminStyle{}, err
	}
	if in.ThumbnailToken == "" {
		return model.AdminStyle{}, apperr.ForUser(apperr.KindInvalidInput, text.AdminStyleThumbnailRequired(l)).On("ThumbnailToken")
	}
	id := ids.New[ids.ImageStyleID](s.d.NewID)
	var row store.ImageaiStyle
	err = s.d.Tx(ctx, func(ctx context.Context) error {
		now := s.d.Now().UTC()
		q := s.d.Q(ctx)
		thumb, err := confirmThumbnail(ctx, s.d.Media, in.Actor.AdminID, in.ThumbnailToken)
		if err != nil {
			return err
		}
		row, err = q.InsertStyle(ctx, store.InsertStyleParams{
			ID: id, Name: name, Label: label, Prompt: prompt, Category: string(in.Category), ThumbnailKey: thumb.ObjectKey, ThumbnailAssetID: &thumb.ID,
			DisplayOrder: in.DisplayOrder, Enabled: in.Enabled, Now: now,
		})
		switch {
		case isUnique(err, nameConstraint):
			return apperr.ForUser(apperr.KindAlreadyExists, text.AdminStyleNameTaken(l))
		case err != nil:
			return fmt.Errorf("admin：新增風格：%w", err)
		}
		return s.record(ctx, in.Actor, styleTarget, id.String(), map[string]any{"name": name, "category": string(in.Category), "enabled": in.Enabled})
	})
	if err != nil {
		return model.AdminStyle{}, err
	}
	return toStyle(row), nil
}

func (s *Service) UpdateStyle(ctx context.Context, in model.UpdateStyleInput) (model.AdminStyle, error) {
	l := loc(ctx)
	if in.Version <= 0 {
		return model.AdminStyle{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "version is required").On("Version")
	}
	label, prompt, err := validateText(ctx, in.Label, in.Prompt)
	if err != nil {
		return model.AdminStyle{}, err
	}
	var row store.ImageaiStyle
	err = s.d.Tx(ctx, func(ctx context.Context) error {
		now := s.d.Now().UTC()
		q := s.d.Q(ctx)
		old, err := q.LockStyle(ctx, in.ID)
		if notFound(err) {
			return styleNotFound(ctx)
		}
		if err != nil {
			return fmt.Errorf("admin：鎖定風格 %s：%w", in.ID, err)
		}
		if old.Version != in.Version {
			return styleStale(ctx)
		}
		key := old.ThumbnailKey
		var newAsset *ids.AssetID
		if in.ThumbnailToken != "" {
			thumb, err := confirmThumbnail(ctx, s.d.Media, in.Actor.AdminID, in.ThumbnailToken)
			if err != nil {
				return err
			}
			key, newAsset = thumb.ObjectKey, &thumb.ID
		}
		if old.IsDefault && !in.Enabled {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.AdminStyleDefaultMustBeEnabled(l))
		}
		row, err = q.UpdateStyle(ctx, store.UpdateStyleParams{
			ID: in.ID, Label: label, Prompt: prompt, ThumbnailKey: key, ThumbnailAssetID: newAsset, DisplayOrder: in.DisplayOrder,
			Enabled: in.Enabled, Now: now, ExpectedVersion: in.Version,
		})
		switch {
		case notFound(err):
			return styleStale(ctx)
		case err != nil:
			return fmt.Errorf("admin：修改風格 %s：%w", in.ID, err)
		}
		if newAsset != nil {
			if err := s.d.Media.MarkDeleted(ctx, media.RetiredAssets(media.AssetIDs(old.ThumbnailAssetID), media.AssetIDs(newAsset))); err != nil {
				return err
			}
		}
		return s.record(ctx, in.Actor, styleTarget, in.ID.String(), map[string]any{"version": row.Version, "changed": changedFields(old, row, newAsset != nil)})
	})
	if err != nil {
		return model.AdminStyle{}, err
	}
	return toStyle(row), nil
}

func (s *Service) SetDefault(ctx context.Context, actor model.Actor, id ids.ImageStyleID, version int64) (model.AdminStyle, error) {
	var out store.ImageaiStyle
	err := s.d.Tx(ctx, func(ctx context.Context) error {
		now := s.d.Now().UTC()
		q := s.d.Q(ctx)
		cur, err := q.GetStyle(ctx, id)
		if notFound(err) {
			return styleNotFound(ctx)
		}
		if err != nil {
			return fmt.Errorf("admin：讀取風格 %s：%w", id, err)
		}
		rows, err := q.LockCategoryStyles(ctx, cur.Category)
		if err != nil {
			return fmt.Errorf("admin：鎖定用途 %s 的風格：%w", cur.Category, err)
		}
		i := slices.IndexFunc(rows, func(r store.ImageaiStyle) bool { return r.ID == id })
		if i < 0 {
			return styleNotFound(ctx)
		}
		target := rows[i]
		if version != 0 && target.Version != version {
			return styleStale(ctx)
		}
		if !target.Enabled {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.AdminStyleDefaultMustBeEnabled(loc(ctx)))
		}
		if target.IsDefault {
			out = target
			return nil
		}
		previous := ""
		cleared, err := q.ClearDefaultStyle(ctx, store.ClearDefaultStyleParams{Now: now, Category: target.Category, ExcludeID: id})
		if err != nil {
			return fmt.Errorf("admin：取消 %s 原本的預設風格：%w", target.Category, err)
		}
		if len(cleared) > 0 {
			previous = cleared[0].String()
		}
		out, err = q.MarkStyleDefault(ctx, store.MarkStyleDefaultParams{ID: id, Now: now})
		if err != nil {
			return fmt.Errorf("admin：設定預設風格 %s：%w", id, err)
		}
		return s.record(ctx, actor, styleTarget, id.String(), map[string]any{"changed": []string{"default_style"}, "version": out.Version, "previous_default": previous})
	})
	if err != nil {
		return model.AdminStyle{}, err
	}
	return toStyle(out), nil
}

func changedFields(old, now store.ImageaiStyle, thumbnail bool) []string {
	var out []string
	for _, c := range []struct {
		name    string
		changed bool
	}{
		{"label", old.Label != now.Label}, {"prompt", old.Prompt != now.Prompt}, {"display_order", old.DisplayOrder != now.DisplayOrder},
		{"enabled", old.Enabled != now.Enabled}, {"thumbnail", thumbnail},
	} {
		if c.changed {
			out = append(out, c.name)
		}
	}
	return out
}

func (s *Service) DeleteStyle(ctx context.Context, actor model.Actor, id ids.ImageStyleID, version int64) error {
	return s.d.Tx(ctx, func(ctx context.Context) error {
		q := s.d.Q(ctx)
		old, err := q.LockStyle(ctx, id)
		if notFound(err) {
			return styleNotFound(ctx)
		}
		if err != nil {
			return fmt.Errorf("admin：鎖定風格 %s：%w", id, err)
		}
		if version != 0 && old.Version != version {
			return styleStale(ctx)
		}
		if old.IsDefault {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.AdminStyleDefaultCannotDelete(loc(ctx)))
		}
		if _, err := q.DeleteStyle(ctx, id); err != nil {
			return fmt.Errorf("admin：刪除風格 %s：%w", id, err)
		}
		if err := s.d.Media.MarkDeleted(ctx, media.RetiredAssets(media.AssetIDs(old.ThumbnailAssetID), nil)); err != nil {
			return err
		}
		return s.record(ctx, actor, styleTarget, id.String(), map[string]any{"name": old.Name, "category": old.Category})
	})
}

func confirmThumbnail(ctx context.Context, m model.Media, adminID ids.AdminID, token string) (media.ConfirmedAsset, error) {
	return media.ConfirmField(ctx, m, media.Uploader{AdminID: adminID}, "ThumbnailToken", token, media.VisibilityPublic)
}
