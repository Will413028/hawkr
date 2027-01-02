package model

import (
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestProductIdentityCoversOnlyTitleAndImages(t *testing.T) {
	t.Parallel()
	cover, body := ids.New[ids.AssetID](uuid.NewV7), ids.New[ids.AssetID](uuid.NewV7)
	base := func() Product {
		return Product{
			Title:       "手作陶杯",
			Gallery:     []Image{{AssetID: cover}},
			Description: []Block{{Image: &Image{AssetID: body}}},
			Skus:        []Sku{{Price: 100, StockQty: 5}},
			Hashtags:    []Hashtag{{Name: "cup"}},
			Version:     1,
		}
	}
	want := ProductIdentity(base())
	for name, change := range map[string]func(*Product){
		"價格":     func(p *Product) { p.Skus[0].Price = 200 },
		"庫存":     func(p *Product) { p.Skus[0].StockQty = 0 },
		"標籤":     func(p *Product) { p.Hashtags[0].Name = "mug" },
		"版本":     func(p *Product) { p.Version = 2 },
		"同一張圖重複": func(p *Product) { p.Gallery = append(p.Gallery, Image{AssetID: body}) },
	} {
		p := base()
		change(&p)
		if got := ProductIdentity(p); got != want {
			t.Errorf("改%s後內容識別變了", name)
		}
	}
	for name, change := range map[string]func(*Product){
		"標題":    func(p *Product) { p.Title = "手作陶碗" },
		"增圖":    func(p *Product) { p.Gallery = append(p.Gallery, Image{AssetID: ids.New[ids.AssetID](uuid.NewV7)}) },
		"刪主圖":   func(p *Product) { p.Gallery = nil },
		"刪說明圖片": func(p *Product) { p.Description = nil },
	} {
		p := base()
		change(&p)
		if got := ProductIdentity(p); got == want {
			t.Errorf("%s後內容識別沒變", name)
		}
	}
}
