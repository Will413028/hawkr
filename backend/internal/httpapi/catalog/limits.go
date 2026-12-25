package catalog

import (
	"unicode/utf8"

	"google.golang.org/protobuf/proto"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/catalog/v1alpha1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	httptext "github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const searchTotalCap int32 = 1000

var (
	maxFilterCategories   = limitOf(&pb.ProductFilter{}, "category_ids").GetMaxItems()
	maxFilterHashtags     = limitOf(&pb.ProductFilter{}, "hashtags").GetMaxItems()
	maxFilterStores       = limitOf(&pb.ProductFilter{}, "store_ids").GetMaxItems()
	maxSearchRunes        = limitOf(&pb.SearchProductsRequest{}, "query").GetMaxRunes()
	maxSuggestRunes       = limitOf(&pb.SuggestProductNamesRequest{}, "query").GetMaxRunes()
	maxMyQueryRunes       = limitOf(&pb.MyProductFilter{}, "query").GetMaxRunes()
	maxAdminQueryRunes    = limitOf(&adminpb.ListProductsRequest{}, "query").GetMaxRunes()
	maxCollectionName     = limitOf(&adminpb.CollectionInput{}, "name").GetMaxRunes()
	maxCollectionProducts = limitOf(&adminpb.CollectionInput{}, "product_ids").GetMaxItems()
)

func limitOf(m proto.Message, field string) *commonpb.Limits {
	f := m.ProtoReflect().Descriptor().Fields().ByName(protoreflectName(field))
	if f == nil {
		panic("httpapi/catalog：找不到欄位 " + field)
	}
	l, _ := proto.GetExtension(f.Options(), commonpb.E_Limits).(*commonpb.Limits)
	if l == nil {
		panic("httpapi/catalog：欄位 " + field + " 沒有宣告 limits")
	}
	return l
}

func tooMany(l uitext.Locale, path string, n int, max int32) error {
	if int32(n) <= max { //nolint:gosec // n 是請求裡 repeated 欄位的長度，遠小於 int32
		return nil
	}
	return rpc.UserFieldError(path, httptext.CommonTooManyItems(l, httptext.CommonTooManyItemsArgs{Max: int(max)}))
}

func tooLong(l uitext.Locale, path, s string, max int32) error {
	if int32(utf8.RuneCountInString(s)) <= max { //nolint:gosec // 請求大小有上限（maxRequestBytes）
		return nil
	}
	return rpc.UserFieldError(path, httptext.CommonTooLong(l, httptext.CommonTooLongArgs{Max: int(max)}))
}
