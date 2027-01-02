package catalog

import (
	"context"
	"slices"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/catalog/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func fullProduct(status catalog.ProductStatus) catalog.Product {
	first := time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)
	cmp := int64(150)
	low, profile := int32(7), ids.From[ids.ShippingProfileID](uuid.UUID{42})
	asset := ids.From[ids.AssetID](uuid.UUID{9})
	return catalog.Product{
		ID: ids.From[ids.ProductID](uuid.UUID{1}), StoreID: idfixture.Store(9002), CategoryID: ids.From[ids.CategoryID](uuid.UUID{2}), Title: "山藥", Status: status, FirstPublishedAt: &first,
		MinPrice: 100, MaxPrice: 120, Currency: "TWD", SalesCount: 31, FavoriteCount: 17, RatingAverage: 4.5, ReviewCount: 6,
		Description: []catalog.Block{
			{Kind: catalog.BlockParagraph, Text: "好吃"},
			{Kind: catalog.BlockImage, Image: &catalog.Image{AssetID: asset, ObjectKey: "img/d", Alt: "描述圖"}},
			{Kind: catalog.BlockList, Items: []string{"甲", "乙"}},
			{Kind: catalog.BlockTable, Rows: [][]string{{"a", "b"}, {"c", "d"}}},
		},
		Gallery:           []catalog.Image{{AssetID: ids.From[ids.AssetID](uuid.UUID{8}), ObjectKey: "img/g", Alt: "主圖"}},
		Axes:              []catalog.Axis{{Name: "顏色", Values: []string{"紅", "藍"}}},
		Skus:              []catalog.Sku{{ID: ids.From[ids.SkuID](uuid.UUID{3}), Option1: "紅", Option2: "S", Price: 100, CompareAtPrice: &cmp, Currency: "TWD", StockQty: 4}, {ID: ids.From[ids.SkuID](uuid.UUID{4}), Option1: "藍", Price: 120, Currency: "TWD", StockQty: 0}},
		Hashtags:          []catalog.Hashtag{{Name: "tea", Display: "Tea"}},
		CreatedAt:         first.Add(-time.Hour),
		UpdatedAt:         first.Add(time.Hour),
		LowStockThreshold: &low,
		ShippingProfileID: &profile,
		Version:           13,
	}
}

func fullSummary(status catalog.ProductStatus, stock int32) catalog.ProductSummary {
	first := time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)
	low := int32(7)
	sku := ids.From[ids.SkuID](uuid.UUID{3})
	return catalog.ProductSummary{
		ID: ids.From[ids.ProductID](uuid.UUID{1}), StoreID: idfixture.Store(9002), CategoryID: ids.From[ids.CategoryID](uuid.UUID{2}), Title: "山藥", Status: status, FirstPublishedAt: &first,
		MinPrice: 100, MaxPrice: 120, Currency: "TWD", SalesCount: 31, FavoriteCount: 17, RatingAverage: 4.5, ReviewCount: 6, CoverKey: "img/cover",
		CreatedAt: first.Add(-time.Hour), TotalStock: stock, SingleSkuID: &sku, LowStockThreshold: &low, Version: 13,
		CompareAtMinPrice: new(int64(130)), CompareAtMaxPrice: new(int64(150)),
	}
}

func unsetFields(m protoreflect.Message, path string) []string {
	all, set := map[string]bool{}, map[string]bool{}
	walk(m, path, all, set)
	var out []string
	for p := range all {
		if !set[p] {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

func walk(m protoreflect.Message, path string, all, set map[string]bool) {
	fields := m.Descriptor().Fields()
	for i := range fields.Len() {
		f := fields.Get(i)
		if f.ContainingOneof() != nil && !f.ContainingOneof().IsSynthetic() {
			continue
		}
		name := path + string(f.Name())
		all[name] = true
		if !m.Has(f) {
			continue
		}
		set[name] = true
		switch {
		case f.IsList() && f.Message() != nil:
			l := m.Get(f).List()
			for j := range l.Len() {
				walk(l.Get(j).Message(), name+"[].", all, set)
			}
		case f.Message() != nil && !f.IsMap() && f.Message().FullName() != "google.protobuf.Timestamp" && f.Message().FullName() != "google.type.Money":
			walk(m.Get(f).Message(), name+".", all, set)
		}
	}
}

func requireAllSet(t *testing.T, name string, msg proto.Message, allowed ...string) {
	t.Helper()
	skip := map[string]bool{}
	for _, a := range allowed {
		skip[a] = true
	}
	for _, f := range unsetFields(msg.ProtoReflect(), "") {
		if !skip[f] {
			t.Errorf("%s 的欄位 %s 沒有設值：映射丟掉了它（或測試的來源資料沒有填）", name, f)
		}
	}
}

func newPresenterForTest(t *testing.T) *Presenter {
	t.Helper()
	p, err := NewPresenter(fakeCards{}, characterize.Stats(t), characterize.Images(t))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPublicProductMapsEveryField(t *testing.T) {
	t.Parallel()
	p := newPresenterForTest(t)
	got, err := p.Product(context.Background(), fullProduct(catalog.StatusActive))
	if err != nil {
		t.Fatal(err)
	}
	requireAllSet(t, "Product", got, "store.review_count", "store.rating_average", "gallery[].asset_id", "description[].image.asset_id")
	if got.GetStore().GetId() != idfixture.Store(9002).String() {
		t.Fatalf("店家卡片 = %v", got.GetStore())
	}
	if got.GetGallery()[0].GetAssetId() != "" {
		t.Fatal("公開讀取不帶資產 ID")
	}
	if got.GetSkus()[0].GetCompareAtPrice().GetUnits() != 150 || got.GetSkus()[0].GetCompareAtPrice().GetCurrencyCode() != "TWD" || got.GetSkus()[0].GetOption2() != "S" {
		t.Fatalf("SKU 的選項與原價 = %v", got.GetSkus()[0])
	}
	if len(got.GetDescription()) != 4 || got.GetDescription()[1].GetImage().GetImage() == nil ||
		len(got.GetDescription()[3].GetTable().GetRows()) != 2 || got.GetDescription()[3].GetTable().GetRows()[1].GetCells()[1] != "d" ||
		got.GetDescription()[2].GetBulletList().GetItems()[1] != "乙" || got.GetDescription()[0].GetParagraph() != "好吃" {
		t.Fatalf("描述 = %v", got.GetDescription())
	}
}

func TestPublicSummaryMapsEveryField(t *testing.T) {
	t.Parallel()
	p := newPresenterForTest(t)
	got, err := p.Summaries(context.Background(), []catalog.ProductSummary{fullSummary(catalog.StatusActive, 5)})
	if err != nil {
		t.Fatal(err)
	}
	requireAllSet(t, "ProductSummary", got[0], "store.review_count", "store.rating_average")
	if want := (uuid.UUID{3}).String(); got[0].GetSingleSkuId() != want {
		t.Fatalf("single_sku_id = %q, want %q", got[0].GetSingleSkuId(), want)
	}
	multi := fullSummary(catalog.StatusActive, 5)
	multi.SingleSkuID = nil
	got, err = p.Summaries(context.Background(), []catalog.ProductSummary{multi})
	if err != nil {
		t.Fatal(err)
	}
	if got[0].SingleSkuId != nil {
		t.Fatalf("a multi-SKU product must leave single_sku_id unset, got %q", got[0].GetSingleSkuId())
	}
}

func TestAvailabilityFollowsStatusAndStock(t *testing.T) {
	t.Parallel()
	p := newPresenterForTest(t)
	ctx := context.Background()
	avail, soldOutA, gone := pb.ProductAvailability_PRODUCT_AVAILABILITY_IN_STOCK, pb.ProductAvailability_PRODUCT_AVAILABILITY_OUT_OF_STOCK, pb.ProductAvailability_PRODUCT_AVAILABILITY_DISCONTINUED
	for _, c := range []struct {
		status catalog.ProductStatus
		want   pb.ProductAvailability
		sku0   pb.ProductAvailability
		sku1   pb.ProductAvailability
	}{
		{catalog.StatusActive, avail, avail, soldOutA},
		{catalog.StatusArchived, gone, gone, gone},
		{catalog.StatusDraft, gone, gone, gone},
	} {
		got, err := p.Product(ctx, fullProduct(c.status))
		if err != nil {
			t.Fatal(err)
		}
		if got.GetAvailability() != c.want || got.GetSkus()[0].GetAvailability() != c.sku0 || got.GetSkus()[1].GetAvailability() != c.sku1 {
			t.Errorf("%s：商品 %v SKU %v/%v，預期 %v %v/%v", c.status, got.GetAvailability(), got.GetSkus()[0].GetAvailability(), got.GetSkus()[1].GetAvailability(), c.want, c.sku0, c.sku1)
		}
		if got.GetSkus()[0].GetStockQty() != 4 {
			t.Errorf("%s：已下架的商品頁仍顯示庫存 %d", c.status, got.GetSkus()[0].GetStockQty())
		}
	}
	soldOut := fullProduct(catalog.StatusActive)
	soldOut.Skus[0].StockQty = 0
	got, err := p.Product(ctx, soldOut)
	if err != nil || got.GetAvailability() != soldOutA {
		t.Fatalf("售完的商品 = %v, %v", got.GetAvailability(), err)
	}
	rows, err := p.Summaries(ctx, []catalog.ProductSummary{
		fullSummary(catalog.StatusActive, 5), fullSummary(catalog.StatusActive, 0), fullSummary(catalog.StatusArchived, 5),
	})
	if err != nil || rows[0].GetAvailability() != avail || rows[1].GetAvailability() != soldOutA || rows[2].GetAvailability() != gone {
		t.Fatalf("列表的可購買性 = %v, %v", rows, err)
	}
}

func TestRatingIsUnsetWithoutReviews(t *testing.T) {
	t.Parallel()
	if rating(0, 0) != nil || rating(4.5, 0) != nil {
		t.Fatal("沒有評價不該有平均評分")
	}
	if got := rating(4.5, 1); got == nil || *got != 4.5 {
		t.Fatalf("有評價 = %v", got)
	}
}

func TestSellerProductMapsEveryField(t *testing.T) {
	t.Parallel()
	images := characterize.Images(t)
	got, err := sellerProduct(images, fullProduct(catalog.StatusArchived))
	if err != nil {
		t.Fatal(err)
	}
	requireAllSet(t, "SellerProduct", got)
	if got.GetEtag() != catalog.Etag(13) || got.GetStatus() != pb.ProductStatus_PRODUCT_STATUS_ARCHIVED || got.GetLowStockThreshold() != 7 || got.GetShippingProfileId() != (uuid.UUID{42}).String() {
		t.Fatalf("etag/狀態/門檻/設定檔 = %q %v %d %q", got.GetEtag(), got.GetStatus(), got.GetLowStockThreshold(), got.GetShippingProfileId())
	}
	if got.GetGallery()[0].GetAssetId() != (uuid.UUID{8}).String() || got.GetDescription()[1].GetImage().GetAssetId() != (uuid.UUID{9}).String() {
		t.Fatal("賣家讀取要帶資產 ID（沿用現有的圖時寫入要用）")
	}
	sums, err := sellerSummaries(images, []catalog.ProductSummary{fullSummary(catalog.StatusDraft, 12)})
	if err != nil {
		t.Fatal(err)
	}
	requireAllSet(t, "SellerProductSummary", sums[0])
	if sums[0].GetTotalStock() != 12 || sums[0].GetEtag() != catalog.Etag(13) {
		t.Fatalf("庫存總和與 etag = %d %q", sums[0].GetTotalStock(), sums[0].GetEtag())
	}
}

func TestSellerSkuAfterStockChange(t *testing.T) {
	t.Parallel()
	sku := catalog.Sku{ID: ids.From[ids.SkuID](uuid.UUID{3}), Option1: "S", Price: 120, Currency: "TWD", StockQty: 4}
	got, err := sellerSku(catalog.SkuState{Sku: sku, Availability: catalog.AvailabilityInStock})
	if err != nil {
		t.Fatal(err)
	}
	if got.GetId() != sku.ID.String() || got.GetOption1() != "S" || got.GetPrice().GetUnits() != 120 || got.GetStockQty() != 4 || got.GetAvailability() != pb.ProductAvailability_PRODUCT_AVAILABILITY_IN_STOCK {
		t.Fatalf("sku = %v", got)
	}
	if got, err := sellerSku(catalog.SkuState{Sku: sku, Availability: catalog.AvailabilityDiscontinued}); err != nil || got.GetStockQty() != 4 || got.GetAvailability() != pb.ProductAvailability_PRODUCT_AVAILABILITY_DISCONTINUED {
		t.Fatalf("不可購買的 SKU = %v", got)
	}
}

func TestAdminProductMapsEveryField(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.m.product = fullProduct(catalog.StatusDraft)
	got, err := r.adm.GetProduct(adminCtx(), connect.NewRequest(&adminpb.GetProductRequest{ProductId: uuid.UUID{1}.String()}))
	if err != nil {
		t.Fatal(err)
	}
	requireAllSet(t, "admin Product", got.Msg.GetProduct(), "gallery[].asset_id", "description[].image.asset_id")
	if got.Msg.GetProduct().GetStoreId() != idfixture.Store(9002).String() || got.Msg.GetProduct().GetStatus() != pb.ProductStatus_PRODUCT_STATUS_DRAFT {
		t.Fatalf("store/狀態 = %v", got.Msg.GetProduct())
	}
	r.m.page = catalog.ProductPage{Items: []catalog.ProductSummary{fullSummary(catalog.StatusActive, 3)}}
	list, err := r.adm.ListProducts(adminCtx(), connect.NewRequest(&adminpb.ListProductsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	requireAllSet(t, "admin ProductSummary", list.Msg.GetProducts()[0])
}

func TestToInputCarriesEveryField(t *testing.T) {
	t.Parallel()
	low, cmp := int32(7), int64(150)
	profileID := uuid.UUID{6: 0x70, 8: 0x80, 15: 42}.String()
	asset := ids.From[ids.AssetID](uuid.UUID{9})
	in, err := toInput(context.Background(), &pb.ProductInput{
		Title: "山藥", CategoryId: uuid.UUID{2}.String(), HashtagInputs: []string{"#tea"}, LowStockThreshold: &low, ShippingProfileId: &profileID,
		Gallery: []*pb.ImageInput{{Source: &pb.ImageInput_StagedToken{StagedToken: "tok"}, Alt: "a"}, {Source: &pb.ImageInput_AssetId{AssetId: asset.String()}}, {}},
		Description: []*pb.DescriptionBlock{
			{Block: &pb.DescriptionBlock_Paragraph{Paragraph: "段"}},
			{Block: &pb.DescriptionBlock_Image{Image: &pb.ImageInput{Source: &pb.ImageInput_StagedToken{StagedToken: "t2"}}}},
			{Block: &pb.DescriptionBlock_BulletList{BulletList: &pb.BulletList{Items: []string{"x"}}}},
			{Block: &pb.DescriptionBlock_Table{Table: &pb.Table{Rows: []*pb.TableRow{{Cells: []string{"1", "2"}}}}}},
			{},
		},
		Axes: []*pb.OptionAxisInput{{Name: "色", Values: []string{"紅"}}},
		Skus: []*pb.SkuInput{{Option1: "紅", Option2: "S", Price: twd(100), CompareAtPrice: twd(cmp), InitialStock: 8}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if in.Title != "山藥" || in.CategoryID != ids.From[ids.CategoryID](uuid.UUID{2}) || in.Hashtags[0] != "#tea" || *in.LowStockThreshold != 7 || in.ShippingProfileID == nil || in.ShippingProfileID.String() != profileID {
		t.Fatalf("純量欄位 = %+v", in)
	}
	if in.Gallery[0].Token != "tok" || in.Gallery[0].Alt != "a" || in.Gallery[1].AssetID != asset || (in.Gallery[2] != catalog.Image{}) {
		t.Fatalf("圖庫 = %+v", in.Gallery)
	}
	d := in.Description
	if d[0].Kind != catalog.BlockParagraph || d[0].Text != "段" || d[1].Kind != catalog.BlockImage || d[1].Image.Token != "t2" ||
		d[2].Kind != catalog.BlockList || d[2].Items[0] != "x" || d[3].Kind != catalog.BlockTable || d[3].Rows[0][1] != "2" || d[4].Kind != "" {
		t.Fatalf("描述 = %+v", d)
	}
	s := in.Skus[0]
	if in.Axes[0].Name != "色" || s.Option1 != "紅" || s.Option2 != "S" || s.Price != 100 || s.Currency != "TWD" || *s.CompareAtPrice != 150 || s.StockQty != 8 {
		t.Fatalf("選項與 SKU = %+v %+v", in.Axes, s)
	}
	if _, err := toInput(context.Background(), &pb.ProductInput{CategoryId: "nope"}); err == nil {
		t.Fatal("壞的分類 ID 要回錯誤")
	}
}
