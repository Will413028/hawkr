package catalog

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	httptext "github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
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

func invalidSentence(l uitext.Locale, reason, field string) uitext.Message {
	switch reason {
	case catalog.ReasonRequired:
		return httptext.CatalogInvalidRequired(l, httptext.CatalogInvalidRequiredArgs{Field: field})
	case catalog.ReasonTooLong:
		return httptext.CatalogInvalidTooLong(l, httptext.CatalogInvalidTooLongArgs{Field: field})
	case catalog.ReasonTooMany:
		return httptext.CatalogInvalidTooMany(l, httptext.CatalogInvalidTooManyArgs{Field: field})
	case catalog.ReasonDuplicate:
		return httptext.CatalogInvalidDuplicate(l, httptext.CatalogInvalidDuplicateArgs{Field: field})
	case catalog.ReasonUnknown:
		return httptext.CatalogInvalidUnknown(l, httptext.CatalogInvalidUnknownArgs{Field: field})
	case catalog.ReasonOutOfRange:
		return httptext.CatalogInvalidOutOfRange(l, httptext.CatalogInvalidOutOfRangeArgs{Field: field})
	case catalog.ReasonInvalid:
		return httptext.CatalogInvalidFormat(l, httptext.CatalogInvalidFormatArgs{Field: field})
	case catalog.ReasonCurrencyMismatch:
		return httptext.CatalogInvalidCurrency(l, httptext.CatalogInvalidCurrencyArgs{Field: field})
	}
	return httptext.CatalogInvalidOther(l, httptext.CatalogInvalidOtherArgs{Field: field})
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
		l := uitext.LocaleFrom(ctx)
		sentence := invalidSentence(l, invalid.Reason, fieldLabel(l, field).String())
		return rpc.WithFieldPaths(apperr.ForUser(apperr.KindInvalidInput, sentence).On(field), paths)
	case errors.Is(err, catalog.ErrProductNotFound):
		return apperr.ForUser(apperr.KindNotFound, httptext.CatalogProductNotFound(uitext.LocaleFrom(ctx)))
	case errors.Is(err, catalog.ErrCollectionNotFound):
		return apperr.ForUser(apperr.KindNotFound, httptext.CatalogCollectionNotFound(uitext.LocaleFrom(ctx)))
	case errors.Is(err, catalog.ErrCollectionVersionConflict):
		return apperr.DeveloperOnly(apperr.KindVersionConflict, "the product set was modified")
	case errors.Is(err, catalog.ErrCollectionCursorStale):
		return rpc.WithFieldPaths(apperr.ForUser(apperr.KindInvalidInput, httptext.CatalogCollectionChanged(uitext.LocaleFrom(ctx))).On("PageToken"), rpc.FieldPaths{"PageToken": "page_token"})
	case errors.Is(err, catalog.ErrEvidenceSnapshotNotFound):
		return apperr.ForUser(apperr.KindNotFound, httptext.CatalogEvidenceNotFound(uitext.LocaleFrom(ctx)))
	case errors.Is(err, catalog.ErrSkuNotFound):
		return apperr.ForUser(apperr.KindNotFound, httptext.CatalogSkuNotFound(uitext.LocaleFrom(ctx)))
	case errors.Is(err, catalog.ErrProductNotPurchasable):
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the product is not purchasable").WithReason(apperr.ReasonProductNotPurchasable)
	case errors.As(err, &batchConflict):
		ids := batchConflict.SortedIDs()
		text := make([]string, len(ids))
		for i, id := range ids {
			text[i] = id.String()
		}
		return apperr.DeveloperOnly(apperr.KindVersionConflict, fmt.Sprintf("%d products were modified", len(ids))).WithMetadata("conflictingProductIds", strings.Join(text, ","))
	case errors.As(err, &batchDrafts):
		text := make([]string, len(batchDrafts.ProductIDs))
		for i, id := range batchDrafts.ProductIDs {
			text[i] = id.String()
		}
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, fmt.Sprintf("%d products are drafts that were never published and cannot be unpublished", len(text))).
			WithReason(apperr.ReasonProductNotPublished).WithMetadata("notPublishedProductIds", strings.Join(text, ","))
	case errors.Is(err, catalog.ErrNotPublished):
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "a draft that was never published cannot be unpublished").WithReason(apperr.ReasonProductNotPublished)
	case errors.Is(err, catalog.ErrVersionConflict):
		return apperr.DeveloperOnly(apperr.KindVersionConflict, "the product was modified")
	case errors.Is(err, catalog.ErrActiveRequiresGalleryImage):
		return apperr.ForUser(apperr.KindFailedPrecondition, catalog.ActiveRequiresGalleryImageText(ctx))
	case errors.Is(err, catalog.ErrActiveMeasure):
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the product has an active takedown measure and cannot be republished").WithReason(apperr.ReasonProductHasActiveMeasure)
	case errors.Is(err, catalog.ErrMatchReviewPending):
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the product has a pending content match review").WithReason(apperr.ReasonContentMatchReviewPending)
	case errors.As(err, &shortage):
		return apperr.ForUser(apperr.KindFailedPrecondition, catalog.StockBelowZeroText(ctx))
	case errors.As(err, &mismatch):
		return apperr.DeveloperOnly(apperr.KindVersionConflict, "the stock of the sku is not the expected quantity").
			WithMetadata("conflictTarget", "stock").
			WithMetadata("currentQuantity", strconv.FormatInt(int64(mismatch.Current), 10))
	case errors.Is(err, catalog.ErrInvalidStockInput):
		return apperr.ForUser(apperr.KindInvalidInput, catalog.StockQuantityInvalidText(ctx))
	}
	return err
}

func fieldLabel(l uitext.Locale, field string) uitext.Message {
	name, _, _ := strings.Cut(field, "[")
	name, _, _ = strings.Cut(name, ".")
	switch name {
	case "Title":
		return httptext.CatalogFieldTitle(l)
	case "CategoryID":
		return httptext.CatalogFieldCategory(l)
	case "Hashtags":
		return httptext.CatalogFieldHashtags(l)
	case "Gallery":
		return httptext.CatalogFieldGallery(l)
	case "Description":
		return httptext.CatalogFieldDescription(l)
	case "Axes":
		return httptext.CatalogFieldAxes(l)
	case "Skus":
		return httptext.CatalogFieldSkus(l)
	case "LowStockThreshold":
		return httptext.CatalogFieldLowStock(l)
	case "ShippingProfileID":
		return httptext.CatalogFieldShippingProfile(l)
	case "Etag":
		return httptext.CatalogFieldVersion(l)
	case "Status", "StockStatus":
		return httptext.CatalogFieldStatus(l)
	case "Sort":
		return httptext.CatalogFieldSort(l)
	case "Name":
		return httptext.CatalogFieldCollectionName(l)
	case "Kind":
		return httptext.CatalogFieldCollectionKind(l)
	case "Rule":
		return httptext.CatalogFieldCollectionRule(l)
	case "ProductIDs":
		return httptext.CatalogFieldCollectionProducts(l)
	case "CategoryIDs":
		return httptext.CatalogFieldCategory(l)
	case "StoreIDs":
		return httptext.CatalogFieldStore(l)
	case "Price":
		return httptext.CatalogFieldPrice(l)
	}
	return httptext.CatalogFieldOther(l)
}
