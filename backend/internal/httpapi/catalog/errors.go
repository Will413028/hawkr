package catalog

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func inputPaths(prefix string) rpc.FieldPaths {
	p := map[string]string{
		"Title":                       "title",
		"CategoryID":                  "category_id",
		"LowStockThreshold":           "low_stock_threshold",
		"ShippingProfileID":           "shipping_profile_id",
		"Hashtags":                    "hashtag_inputs",
		"Gallery":                     "gallery",
		"Gallery[]":                   "gallery[]",
		"Gallery[].AssetID":           "gallery[].asset_id",
		"Gallery[].Alt":               "gallery[].alt",
		"Axes":                        "axes",
		"Axes[]":                      "axes[]",
		"Axes[].Name":                 "axes[].name",
		"Axes[].Values":               "axes[].values",
		"Axes[].Values[]":             "axes[].values[]",
		"Skus":                        "skus",
		"Skus[]":                      "skus[]",
		"Skus[].Option1":              "skus[].option1",
		"Skus[].Option2":              "skus[].option2",
		"Skus[].Price":                "skus[].price",
		"Skus[].CompareAtPrice":       "skus[].compare_at_price",
		"Skus[].StockQty":             "skus[].initial_stock",
		"Description":                 "description",
		"Description[]":               "description[]",
		"Description[].Kind":          "description[]",
		"Description[].Text":          "description[].paragraph",
		"Description[].Image":         "description[].image",
		"Description[].Image.AssetID": "description[].image.asset_id",
		"Description[].Image.Alt":     "description[].image.alt",
		"Description[].Items":         "description[].bullet_list.items",
		"Description[].Items[]":       "description[].bullet_list.items[]",
		"Description[].Rows":          "description[].table.rows",
		"Description[].Rows[]":        "description[].table.rows[]",
		"Description[].Rows[][]":      "description[].table.rows[].cells[]",
		"Description.Image":           "description",
	}
	out := make(rpc.FieldPaths, len(p))
	for k, v := range p {
		out[k] = prefix + v
	}
	return out
}

var (
	createPaths        = inputPaths("product.")
	updatePaths        = merge(inputPaths("product."), rpc.FieldPaths{"Etag": "etag"})
	statusPaths        = rpc.FieldPaths{"Status": "status", "Etag": "etag"}
	deletePaths        = rpc.FieldPaths{"Etag": "etag"}
	adjustPaths        = rpc.FieldPaths{"RequestID": "request_id", "Delta": "delta"}
	setPaths           = rpc.FieldPaths{"RequestID": "request_id", "Quantity": "quantity"}
	batchPaths         = rpc.FieldPaths{"Items": "items", "Etag": "items[].etag"}
	sellerListPaths    = rpc.FieldPaths{"Status": "filter.status", "StockStatus": "filter.stock_status"}
	publicListPaths    = rpc.FieldPaths{"Sort": "sort", "Hashtags": "filter.hashtags"}
	filterOptionsPaths = rpc.FieldPaths{"Hashtags": "filter.hashtags"}
	noPaths            = rpc.FieldPaths{}
	collectionPaths    = rpc.FieldPaths{
		"Kind": "collection.kind", "Name": "collection.name", "Rule": "collection.rule_filter", "Sort": "collection.rule_sort",
		"ProductIDs": "collection.product_ids", "CategoryIDs": "collection.rule_filter.category_ids", "Hashtags": "collection.rule_filter.hashtags",
		"StoreIDs": "collection.rule_filter.store_ids", "Price": "collection.rule_filter.price_min", "Etag": "etag",
	}
)

func merge(a, b rpc.FieldPaths) rpc.FieldPaths {
	out := make(rpc.FieldPaths, len(a)+len(b))
	for _, m := range []rpc.FieldPaths{a, b} {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

var imageRefIndex = regexp.MustCompile(`^Description\.Image\[\d+\]$`)

var reasonText = map[string]string{
	catalog.ReasonRequired:         "必填",
	catalog.ReasonTooLong:          "太長",
	catalog.ReasonTooMany:          "數量超過上限",
	catalog.ReasonDuplicate:        "重複",
	catalog.ReasonUnknown:          "不在可選的範圍內",
	catalog.ReasonOutOfRange:       "超出允許的範圍",
	catalog.ReasonInvalid:          "格式不正確",
	catalog.ReasonCurrencyMismatch: "的幣別與店家幣別不符",
}

func failure(ctx context.Context, err error, paths rpc.FieldPaths) error {
	if err == nil {
		return nil
	}
	var invalid *catalog.InvalidInputError
	var shortage *catalog.InsufficientStockError
	var mismatch *catalog.StockMismatchError
	var batchConflict *catalog.BatchVersionConflictError
	var batchDrafts *catalog.BatchNotPublishedError
	switch {
	case errors.As(err, &invalid):
		field := invalid.Field
		if imageRefIndex.MatchString(field) {
			field = "Description.Image"
		}
		text := reasonText[invalid.Reason]
		if text == "" {
			text = "不合法"
		}
		return rpc.WithFieldPaths(apperr.InvalidInputOn([]string{field}, "%s", fieldLabel(field)+text), paths)
	case errors.Is(err, catalog.ErrProductNotFound):
		return apperr.NotFound("找不到這個商品")
	case errors.Is(err, catalog.ErrCollectionNotFound):
		return apperr.NotFound("找不到這個商品集合")
	case errors.Is(err, catalog.ErrCollectionVersionConflict):
		return apperr.VersionConflict("the product set was modified")
	case errors.Is(err, catalog.ErrCollectionCursorStale):
		return rpc.WithFieldPaths(apperr.InvalidInputOn([]string{"PageToken"}, "商品集合已經變更，請從第一頁重新讀取"), rpc.FieldPaths{"PageToken": "page_token"})
	case errors.Is(err, catalog.ErrEvidenceSnapshotNotFound):
		return apperr.NotFound("找不到商品證據快照")
	case errors.Is(err, catalog.ErrSkuNotFound):
		return apperr.NotFound("找不到這個規格")
	case errors.Is(err, catalog.ErrProductNotPurchasable):
		return apperr.FailedPrecondition("the product is not purchasable").WithReason(apperr.ReasonProductNotPurchasable)
	case errors.As(err, &batchConflict):
		ids := batchConflict.SortedIDs()
		text := make([]string, len(ids))
		for i, id := range ids {
			text[i] = id.String()
		}
		return apperr.VersionConflict("%d products were modified", len(ids)).WithMetadata("conflictingProductIds", strings.Join(text, ","))
	case errors.As(err, &batchDrafts):
		text := make([]string, len(batchDrafts.ProductIDs))
		for i, id := range batchDrafts.ProductIDs {
			text[i] = id.String()
		}
		return apperr.FailedPrecondition("%d products are drafts that were never published and cannot be unpublished", len(text)).
			WithReason(apperr.ReasonProductNotPublished).WithMetadata("notPublishedProductIds", strings.Join(text, ","))
	case errors.Is(err, catalog.ErrNotPublished):
		return apperr.FailedPrecondition("a draft that was never published cannot be unpublished").WithReason(apperr.ReasonProductNotPublished)
	case errors.Is(err, catalog.ErrVersionConflict):
		return apperr.VersionConflict("the product was modified")
	case errors.Is(err, catalog.ErrActiveRequiresGalleryImage):
		return apperr.FailedPrecondition("%s", catalog.ActiveRequiresGalleryImageText(ctx))
	case errors.Is(err, catalog.ErrActiveMeasure):
		return apperr.FailedPrecondition("the product has an active takedown measure and cannot be republished").WithReason(apperr.ReasonProductHasActiveMeasure)
	case errors.Is(err, catalog.ErrMatchReviewPending):
		return apperr.FailedPrecondition("the product has a pending content match review").WithReason(apperr.ReasonContentMatchReviewPending)
	case errors.As(err, &shortage):
		return apperr.FailedPrecondition("%s", catalog.StockBelowZeroText(ctx))
	case errors.As(err, &mismatch):
		return apperr.VersionConflict("the stock of the sku is not the expected quantity").
			WithMetadata("conflictTarget", "stock").
			WithMetadata("currentQuantity", strconv.FormatInt(int64(mismatch.Current), 10))
	case errors.Is(err, catalog.ErrInvalidStockInput):
		return apperr.InvalidInput("%s", catalog.StockQuantityInvalidText(ctx))
	}
	return err
}

func fieldLabel(field string) string {
	name, _, _ := strings.Cut(field, "[")
	name, _, _ = strings.Cut(name, ".")
	switch name {
	case "Title":
		return "商品標題"
	case "CategoryID":
		return "分類"
	case "Hashtags":
		return "標籤"
	case "Gallery":
		return "主圖"
	case "Description":
		return "描述"
	case "Axes":
		return "選項軸"
	case "Skus":
		return "規格"
	case "LowStockThreshold":
		return "低庫存門檻"
	case "ShippingProfileID":
		return "運送設定檔"
	case "Etag":
		return "etag"
	case "Status", "StockStatus":
		return "狀態"
	case "Sort":
		return "排序"
	case "Name":
		return "集合名稱"
	case "Kind":
		return "集合種類"
	case "Rule":
		return "集合規則"
	case "ProductIDs":
		return "集合商品"
	case "CategoryIDs":
		return "分類"
	case "StoreIDs":
		return "店家"
	case "Price":
		return "價格區間"
	}
	return "欄位"
}
