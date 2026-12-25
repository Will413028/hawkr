package home

import (
	"context"
	"encoding/json"
	"fmt"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Will413028/hawkr/backend/internal/modules/discovery/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
)

type Audit interface {
	Record(ctx context.Context, entry adminaudit.Entry) error
}

type Deps struct {
	DB          *db.DB
	Collections Collections
	Audit       Audit
}

type Service struct{ d Deps }

func New(d Deps) *Service {
	if d.DB == nil || d.Collections == nil || d.Audit == nil {
		panic("discovery/home: missing dependency")
	}
	return &Service{d: d}
}

func (s *Service) GetLayout(ctx context.Context) (model.HomeLayout, error) {
	var out model.HomeLayout
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		version, err := q.GetHomeLayoutVersion(ctx)
		if err != nil {
			return err
		}
		rows, err := q.ListHomeBlocks(ctx)
		if err != nil {
			return err
		}
		out = model.HomeLayout{Version: version, Blocks: make([]model.HomeBlock, len(rows))}
		for i, row := range rows {
			title, err := decodeLocalizedText(row.Title)
			if err != nil {
				return fmt.Errorf("discovery: home block %d title: %w", row.Position, err)
			}
			intro, err := decodeLocalizedText(row.Intro)
			if err != nil {
				return fmt.Errorf("discovery: home block %d intro: %w", row.Position, err)
			}
			out.Blocks[i] = model.HomeBlock{
				Position: row.Position, Kind: model.HomeBlockKind(row.Kind), CollectionID: fromNullableUUID(row.CollectionID),
				TitleZhTW: title.ZhTW, TitleEn: title.En, IntroZhTW: intro.ZhTW, IntroEn: intro.En,
			}
		}
		return nil
	})
	return out, err
}

func (s *Service) ReplaceLayout(ctx context.Context, actor adminaudit.Actor, expectedVersion int64, input []model.HomeBlockInput) (model.HomeLayout, error) {
	blocks, err := s.normalize(ctx, input)
	if err != nil {
		return model.HomeLayout{}, err
	}
	var out model.HomeLayout
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		state, err := q.LockHomeLayoutState(ctx)
		if err != nil {
			return err
		}
		if state != expectedVersion {
			return model.ErrHomeLayoutVersionConflict
		}
		if err := q.DeleteHomeBlocks(ctx); err != nil {
			return err
		}
		version, err := q.UpdateHomeLayoutVersion(ctx)
		if err != nil {
			return err
		}
		for _, block := range blocks {
			title, err := json.Marshal(localizedText{ZhTW: block.TitleZhTW, En: block.TitleEn})
			if err != nil {
				return err
			}
			intro, err := json.Marshal(localizedText{ZhTW: block.IntroZhTW, En: block.IntroEn})
			if err != nil {
				return err
			}
			if err := q.InsertHomeBlock(ctx, store.InsertHomeBlockParams{
				Position: block.Position, Kind: string(block.Kind), CollectionID: toNullableUUID(block.CollectionID),
				Title: title, Intro: intro,
			}); err != nil {
				return err
			}
		}
		out = model.HomeLayout{Version: version, Blocks: blocks}
		return s.d.Audit.Record(ctx, adminaudit.Entry{
			Actor: actor, TargetType: "discovery_home_layout", TargetID: "singleton",
			Detail: map[string]any{"version": version, "blocks": auditBlocks(blocks)},
		})
	})
	return out, err
}

func (s *Service) normalize(ctx context.Context, input []model.HomeBlockInput) ([]model.HomeBlock, error) {
	if len(input) > model.MaxHomeBlocks {
		return nil, &LayoutInputError{Index: -1, Field: "blocks", Problem: LayoutTooManyBlocks}
	}
	out := make([]model.HomeBlock, len(input))
	for i, block := range input {
		if !block.Kind.Valid() {
			return nil, inputError(i, "kind", LayoutKindInvalid)
		}
		if block.Kind == model.HomeBlockCollection {
			if block.CollectionID == nil || *block.CollectionID == (uuid.UUID{}) {
				return nil, inputError(i, "collection_id", LayoutCollectionRequired)
			}
			exists, err := s.d.Collections.CollectionExists(ctx, *block.CollectionID)
			if err != nil {
				return nil, err
			}
			if !exists {
				return nil, inputError(i, "collection_id", LayoutCollectionNotFound)
			}
		} else if block.CollectionID != nil {
			return nil, inputError(i, "collection_id", LayoutCollectionNotAllowed)
		}
		titleZhTW, err := normalizeText(i, "title_zh_tw", block.TitleZhTW, true)
		if err != nil {
			return nil, err
		}
		titleEn, err := normalizeText(i, "title_en", block.TitleEn, true)
		if err != nil {
			return nil, err
		}
		introZhTW, err := normalizeText(i, "intro_zh_tw", block.IntroZhTW, false)
		if err != nil {
			return nil, err
		}
		introEn, err := normalizeText(i, "intro_en", block.IntroEn, false)
		if err != nil {
			return nil, err
		}
		out[i] = model.HomeBlock{
			Position: int32(i + 1), Kind: block.Kind, CollectionID: block.CollectionID,
			TitleZhTW: titleZhTW, TitleEn: titleEn, IntroZhTW: introZhTW, IntroEn: introEn,
		}
	}
	return out, nil
}

func normalizeText(index int, field, value string, required bool) (string, error) {
	value = trimtext.Trim(value)
	runes := utf8.RuneCountInString(value)
	if required && runes == 0 {
		return "", inputError(index, field, LayoutTitleRequired)
	}
	if runes > model.MaxHomeBlockTextRunes {
		return "", inputError(index, field, LayoutTextTooLong)
	}
	return value, nil
}

func inputError(index int, field string, problem LayoutProblem) error {
	return &LayoutInputError{Index: index, Field: field, Problem: problem}
}

type auditBlock struct {
	Kind         model.HomeBlockKind `json:"kind"`
	CollectionID *uuid.UUID          `json:"collection_id,omitempty"`
}

type localizedText struct {
	ZhTW string `json:"zh-TW"`
	En   string `json:"en"`
}

func decodeLocalizedText(raw []byte) (localizedText, error) {
	var text localizedText
	if err := json.Unmarshal(raw, &text); err != nil {
		return localizedText{}, err
	}
	return text, nil
}

func auditBlocks(blocks []model.HomeBlock) []auditBlock {
	out := make([]auditBlock, len(blocks))
	for i, block := range blocks {
		out[i] = auditBlock{Kind: block.Kind}
		if block.Kind == model.HomeBlockCollection {
			out[i].CollectionID = block.CollectionID
		}
	}
	return out
}

func fromNullableUUID(value pgtype.UUID) *uuid.UUID {
	if !value.Valid {
		return nil
	}
	id := uuid.UUID(value.Bytes)
	return &id
}

func toNullableUUID(id *uuid.UUID) pgtype.UUID {
	if id == nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: *id, Valid: true}
}
