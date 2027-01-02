package description

import (
	"encoding/json"
	"fmt"
	"unicode/utf8"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
)

func Normalize(field string, blocks []model.Block) ([]model.Block, error) {
	if len(blocks) > model.MaxProductInputDescription {
		return nil, model.Invalid(field, model.ReasonTooMany)
	}
	out := make([]model.Block, 0, len(blocks))
	images := 0
	budget := textBudget{field: field}
	for i, b := range blocks {
		f := fmt.Sprintf("%s[%d]", field, i)
		switch b.Kind {
		case model.BlockParagraph:
			text := trimtext.Trim(b.Text)
			if err := checkText(f+".Text", text, 0, false); err != nil {
				return nil, err
			}
			if err := budget.add(text); err != nil {
				return nil, err
			}
			out = append(out, model.Block{Kind: b.Kind, Text: text})
		case model.BlockImage:
			if b.Image == nil {
				return nil, model.Invalid(f+".Image", model.ReasonRequired)
			}
			images++
			if images > model.MaxProductInputDescriptionImageItems {
				return nil, model.Invalid(field, model.ReasonTooMany)
			}
			img, err := NormalizeImage(f+".Image", *b.Image)
			if err != nil {
				return nil, err
			}
			out = append(out, model.Block{Kind: b.Kind, Image: &img})
		case model.BlockList:
			if len(b.Items) == 0 {
				return nil, model.Invalid(f+".Items", model.ReasonRequired)
			}
			if len(b.Items) > model.MaxBulletListItems {
				return nil, model.Invalid(f+".Items", model.ReasonTooMany)
			}
			items := make([]string, len(b.Items))
			for j, it := range b.Items {
				items[j] = trimtext.Trim(it)
				if err := checkText(fmt.Sprintf("%s.Items[%d]", f, j), items[j], model.MaxBulletListItemsRunes, false); err != nil {
					return nil, err
				}
				if err := budget.add(items[j]); err != nil {
					return nil, err
				}
			}
			out = append(out, model.Block{Kind: b.Kind, Items: items})
		case model.BlockTable:
			rows, err := normalizeTable(f+".Rows", b.Rows, &budget)
			if err != nil {
				return nil, err
			}
			out = append(out, model.Block{Kind: b.Kind, Rows: rows})
		default:
			return nil, model.Invalid(f+".Kind", model.ReasonUnknown)
		}
	}
	return out, nil
}

func NormalizeImage(field string, img model.Image) (model.Image, error) {
	hasToken, hasAsset := img.Token != "", !img.AssetID.IsZero()
	if hasToken == hasAsset {
		return model.Image{}, model.Invalid(field, model.ReasonInvalid)
	}
	alt := trimtext.Trim(img.Alt)
	if utf8.RuneCountInString(alt) > model.MaxImageInputAltRunes {
		return model.Image{}, model.Invalid(field+".Alt", model.ReasonTooLong)
	}
	return model.Image{Token: img.Token, AssetID: img.AssetID, Alt: alt}, nil
}

func normalizeTable(field string, rows [][]string, budget *textBudget) ([][]string, error) {
	if len(rows) == 0 {
		return nil, model.Invalid(field, model.ReasonRequired)
	}
	if len(rows) > model.MaxTableRows {
		return nil, model.Invalid(field, model.ReasonTooMany)
	}
	width := len(rows[0])
	if width == 0 {
		return nil, model.Invalid(field, model.ReasonRequired)
	}
	if width > model.MaxTableRowCells {
		return nil, model.Invalid(field, model.ReasonTooMany)
	}
	out := make([][]string, len(rows))
	for r, row := range rows {
		if len(row) != width {
			return nil, model.Invalid(fmt.Sprintf("%s[%d]", field, r), model.ReasonInvalid)
		}
		out[r] = make([]string, width)
		for c, cell := range row {
			out[r][c] = trimtext.Trim(cell)
			if err := checkText(fmt.Sprintf("%s[%d][%d]", field, r, c), out[r][c], model.MaxTableRowCellsRunes, true); err != nil {
				return nil, err
			}
			if err := budget.add(out[r][c]); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

type textBudget struct {
	field string
	used  int
}

func (b *textBudget) add(s string) error {
	b.used += utf8.RuneCountInString(s)
	if b.used > model.MaxProductInputDescriptionTotalRunes {
		return model.Invalid(b.field, model.ReasonTooLong)
	}
	return nil
}

func checkText(field, s string, max int, allowEmpty bool) error {
	if s == "" && !allowEmpty {
		return model.Invalid(field, model.ReasonRequired)
	}
	if max > 0 && utf8.RuneCountInString(s) > max {
		return model.Invalid(field, model.ReasonTooLong)
	}
	return nil
}

func ImageRefs(blocks []model.Block) []*model.Image {
	var out []*model.Image
	for i := range blocks {
		if blocks[i].Kind == model.BlockImage && blocks[i].Image != nil {
			out = append(out, blocks[i].Image)
		}
	}
	return out
}

func Text(blocks []model.Block) string {
	var parts []string
	for _, b := range blocks {
		switch b.Kind {
		case model.BlockParagraph:
			parts = append(parts, b.Text)
		case model.BlockList:
			parts = append(parts, b.Items...)
		case model.BlockTable:
			for _, row := range b.Rows {
				for _, cell := range row {
					if cell != "" {
						parts = append(parts, cell)
					}
				}
			}
		case model.BlockImage:
		}
	}
	return joinSpace(parts)
}

func joinSpace(parts []string) string {
	n := 0
	for _, p := range parts {
		n += len(p) + 1
	}
	b := make([]byte, 0, n)
	for i, p := range parts {
		if i > 0 {
			b = append(b, ' ')
		}
		b = append(b, p...)
	}
	return string(b)
}

type stored struct {
	Type    string       `json:"type"`
	Text    string       `json:"text,omitempty"`
	AssetID *ids.AssetID `json:"asset_id,omitempty"`
	Items   []string     `json:"items,omitempty"`
	Rows    [][]string   `json:"rows,omitempty"`
}

func Encode(blocks []model.Block) ([]byte, error) {
	out := make([]stored, 0, len(blocks))
	for _, b := range blocks {
		s := stored{Type: string(b.Kind)}
		switch b.Kind {
		case model.BlockParagraph:
			s.Text = b.Text
		case model.BlockImage:
			if b.Image == nil || b.Image.AssetID.IsZero() {
				return nil, fmt.Errorf("catalog: description image block without asset")
			}
			id := b.Image.AssetID
			s.AssetID = &id
		case model.BlockList:
			s.Items = b.Items
		case model.BlockTable:
			s.Rows = b.Rows
		default:
			return nil, fmt.Errorf("catalog: unknown block kind %q", b.Kind)
		}
		out = append(out, s)
	}
	return json.Marshal(out)
}

func Decode(raw []byte, images map[ids.AssetID]model.Image) ([]model.Block, error) {
	var in []stored
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, fmt.Errorf("catalog: decode description: %w", err)
	}
	out := make([]model.Block, 0, len(in))
	for _, s := range in {
		b := model.Block{Kind: model.BlockKind(s.Type)}
		switch b.Kind {
		case model.BlockParagraph:
			b.Text = s.Text
		case model.BlockImage:
			if s.AssetID == nil {
				return nil, fmt.Errorf("catalog: stored image block without asset_id")
			}
			img, ok := images[*s.AssetID]
			if !ok {
				return nil, fmt.Errorf("catalog: stored image block points at missing asset %s", *s.AssetID)
			}
			b.Image = &img
		case model.BlockList:
			b.Items = s.Items
		case model.BlockTable:
			b.Rows = s.Rows
		default:
			return nil, fmt.Errorf("catalog: stored unknown block kind %q", s.Type)
		}
		out = append(out, b)
	}
	return out, nil
}
