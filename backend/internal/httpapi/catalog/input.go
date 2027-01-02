package catalog

import (
	"cmp"
	"context"
	"fmt"
	"strconv"
	"strings"
	"uuid"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/catalog/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/money"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func toInput(ctx context.Context, in *pb.ProductInput) (catalog.ProductInput, error) {
	out := catalog.ProductInput{Title: in.GetTitle(), Hashtags: in.GetHashtagInputs(), LowStockThreshold: in.LowStockThreshold}
	if raw := in.ShippingProfileId; raw != nil {
		id, err := rpc.ParseEntityUUID[ids.ShippingProfileID]("product.shipping_profile_id", *raw)
		if err != nil {
			return out, err
		}
		out.ShippingProfileID = &id
	}
	if raw := in.GetCategoryId(); raw != "" {
		id, err := rpc.ParseEntityUUID[ids.CategoryID]("product.category_id", raw)
		if err != nil {
			return out, err
		}
		out.CategoryID = id
	}
	for _, g := range in.GetGallery() {
		img, err := toImageInput(g, "product.gallery")
		if err != nil {
			return out, err
		}
		out.Gallery = append(out.Gallery, img)
	}
	for _, b := range in.GetDescription() {
		blk, err := toBlockInput(b)
		if err != nil {
			return out, err
		}
		out.Description = append(out.Description, blk)
	}
	for _, a := range in.GetAxes() {
		out.Axes = append(out.Axes, catalog.Axis{Name: a.GetName(), Values: a.GetValues()})
	}
	for i, s := range in.GetSkus() {
		at := fmt.Sprintf("product.skus[%d]", i)
		currency, price, err := rpc.ParseMoney(ctx, at+".price", s.GetPrice())
		if err != nil {
			return out, err
		}
		compareCurrency, compareAt, err := rpc.ParseOptionalMoney(ctx, at+".compare_at_price", s.GetCompareAtPrice())
		if err != nil {
			return out, err
		}
		if compareAt != nil && compareCurrency != currency {
			return out, rpc.DeveloperFieldError(at+".compare_at_price", at+".compare_at_price must use the same currency as price")
		}
		out.Skus = append(out.Skus, catalog.SkuInput{
			Option1: s.GetOption1(), Option2: s.GetOption2(), Price: price, CompareAtPrice: compareAt, Currency: currency, StockQty: s.GetInitialStock(),
		})
	}
	return out, nil
}

func toImageInput(in *pb.ImageInput, path string) (catalog.Image, error) {
	img := catalog.Image{Alt: in.GetAlt()}
	switch src := in.GetSource().(type) {
	case *pb.ImageInput_StagedToken:
		img.Token = src.StagedToken
	case *pb.ImageInput_AssetId:
		id, err := rpc.ParseEntityUUID[ids.AssetID](path, src.AssetId)
		if err != nil {
			return img, err
		}
		img.AssetID = id
	}
	return img, nil
}

func toBlockInput(in *pb.DescriptionBlock) (catalog.Block, error) {
	switch b := in.GetBlock().(type) {
	case *pb.DescriptionBlock_Paragraph:
		return catalog.Block{Kind: catalog.BlockParagraph, Text: b.Paragraph}, nil
	case *pb.DescriptionBlock_Image:
		img, err := toImageInput(b.Image, "product.description")
		if err != nil {
			return catalog.Block{}, err
		}
		return catalog.Block{Kind: catalog.BlockImage, Image: &img}, nil
	case *pb.DescriptionBlock_BulletList:
		return catalog.Block{Kind: catalog.BlockList, Items: b.BulletList.GetItems()}, nil
	case *pb.DescriptionBlock_Table:
		rows := make([][]string, len(b.Table.GetRows()))
		for i, r := range b.Table.GetRows() {
			rows[i] = r.GetCells()
		}
		return catalog.Block{Kind: catalog.BlockTable, Rows: rows}, nil
	}
	return catalog.Block{}, nil
}

func publicFilter(l uitext.Locale, in *pb.ProductFilter) (catalog.PublicFilter, []string, error) {
	if in == nil {
		in = &pb.ProductFilter{}
	}
	f, err := sharedFilter(l, "filter", filterFields{
		categoryIDs: in.GetCategoryIds(), hashtags: in.GetHashtags(), hashtagMatch: in.GetHashtagMatch(), storeIDs: in.GetStoreIds(), onSale: in.GetOnSale(),
	})
	if err != nil {
		return f, nil, err
	}
	if in.PriceMin != nil || in.PriceMax != nil {
		f.PriceMin, f.PriceMax = in.PriceMin, in.PriceMax
		f.PriceCurrency = buyerCurrency()
	}
	return f, filterScope(in.GetCategoryIds(), f, in.GetHashtags(), in.GetHashtagMatch(), in.GetStoreIds(), in.GetOnSale()), nil
}

func searchInput(l uitext.Locale, rawQuery string, in *pb.ProductFilter) (catalog.PublicFilter, []string, error) {
	query := normalizeQuery(rawQuery)
	if err := tooLong(l, "query", query, maxSearchRunes); err != nil {
		return catalog.PublicFilter{}, nil, err
	}
	f, parts, err := publicFilter(l, in)
	if err != nil {
		return f, nil, err
	}
	f.Query = query
	return f, parts, nil
}

func ruleFilter(ctx context.Context, prefix string, in *adminpb.CollectionRuleFilter) (catalog.PublicFilter, error) {
	l := uitext.LocaleFrom(ctx)
	f, err := sharedFilter(l, prefix, filterFields{
		categoryIDs: in.GetCategoryIds(), hashtags: in.GetHashtags(), hashtagMatch: in.GetHashtagMatch(), storeIDs: in.GetStoreIds(), onSale: in.GetOnSale(),
	})
	if err != nil {
		return f, err
	}
	minCurrency, priceMin, err := rpc.ParseOptionalMoney(ctx, prefix+".price_min", in.GetPriceMin())
	if err != nil {
		return f, err
	}
	maxCurrency, priceMax, err := rpc.ParseOptionalMoney(ctx, prefix+".price_max", in.GetPriceMax())
	if err != nil {
		return f, err
	}
	if priceMin != nil && priceMax != nil && minCurrency != maxCurrency {
		return f, rpc.DeveloperFieldError(prefix+".price_max", prefix+".price_max must use the same currency as price_min")
	}
	f.PriceMin, f.PriceMax = priceMin, priceMax
	f.PriceCurrency = cmp.Or(minCurrency, maxCurrency)
	return f, nil
}

func buyerCurrency() string {
	currency, _ := money.CurrencyForRegion(money.DefaultBuyerRegion)
	return currency
}

type filterFields struct {
	categoryIDs  []string
	hashtags     []string
	hashtagMatch pb.HashtagMatch
	storeIDs     []string
	onSale       bool
}

func sharedFilter(l uitext.Locale, prefix string, in filterFields) (catalog.PublicFilter, error) {
	var f catalog.PublicFilter
	if err := tooMany(l, prefix+".category_ids", len(in.categoryIDs), maxFilterCategories); err != nil {
		return f, err
	}
	if err := tooMany(l, prefix+".hashtags", len(in.hashtags), maxFilterHashtags); err != nil {
		return f, err
	}
	if err := tooMany(l, prefix+".store_ids", len(in.storeIDs), maxFilterStores); err != nil {
		return f, err
	}
	for _, raw := range in.categoryIDs {
		id, err := rpc.ParseEntityUUID[ids.CategoryID](prefix+".category_ids", raw)
		if err != nil {
			return f, err
		}
		f.CategoryIDs = append(f.CategoryIDs, id)
	}
	for _, raw := range in.storeIDs {
		id, err := rpc.ParseEntityID[ids.StoreID](prefix+".store_ids", raw)
		if err != nil {
			return f, err
		}
		f.StoreIDs = append(f.StoreIDs, id)
	}
	f.Hashtags = in.hashtags
	f.HashtagAll = in.hashtagMatch == pb.HashtagMatch_HASHTAG_MATCH_ALL
	f.OnSale = in.onSale
	return f, nil
}

func filterScope(categoryIDs []string, f catalog.PublicFilter, hashtags []string, match pb.HashtagMatch, storeIDs []string, onSale bool) []string {
	return []string{
		strings.Join(categoryIDs, ","), optInt(f.PriceMin), optInt(f.PriceMax), f.PriceCurrency,
		strings.Join(hashtags, ","), match.String(), strings.Join(storeIDs, ","), strconv.FormatBool(onSale),
	}
}

func optInt(v *int64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatInt(*v, 10)
}

func requestID(raw string) (uuid.UUID, error) {
	id, err := rpc.ParseRequestID(raw)
	if err != nil {
		return uuid.UUID{}, err
	}
	if id == nil {
		return uuid.UUID{}, rpc.DeveloperFieldError("request_id", "request_id is required")
	}
	return *id, nil
}

func normalizeQuery(q string) string { return trimtext.Trim(q) }
