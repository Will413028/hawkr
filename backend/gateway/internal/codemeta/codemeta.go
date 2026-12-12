package codemeta

const (
	AfterSaleAppealStateNone          = "0"
	AfterSaleAppealStateAppealed      = "10"
	AfterSaleAppealStateInvestigating = "20"
	AfterSaleAppealStateResolved      = "30"
)

const (
	WeightUnitKG    = "3301"
	WeightUnitCatty = "3302"
	WeightUnitGram  = "3303"
)

func IsValidWeightUnit(value string) bool {
	switch value {
	case WeightUnitKG, WeightUnitCatty, WeightUnitGram:
		return true
	default:
		return false
	}
}

var DelegationAuditActions = map[string]struct{}{
	"STOREFRONT_UPDATE": {}, "STOREFRONT_LOGO_UPDATE": {}, "STOREFRONT_COVER_UPDATE": {},
	"PRODUCT_CREATE": {}, "PRODUCT_UPDATE": {}, "PRODUCT_PUBLISH": {},
	"PRODUCT_UNPUBLISH": {}, "PRODUCT_BATCH_UNPUBLISH": {},
	"PRODUCT_DELETE": {}, "PRODUCT_STOCK_ADJUST": {}, "PRODUCT_STOCK_SET": {}, "PRODUCT_DRAFT": {},
	"POST_CREATE": {}, "POST_UPDATE": {}, "POST_PUBLISH": {},
	"POST_UNPUBLISH": {}, "POST_SCHEDULE": {},
	"ORDER_PII_REVEAL": {},
	"STOREFRONT_READ":  {}, "PRODUCT_READ": {}, "POST_READ": {}, "ORDER_READ": {},
	"AUDIT_CORRECTION": {}, "MEDIA_UPLOAD": {},
}

func IsKnownDelegationAuditAction(action string) bool {
	_, ok := DelegationAuditActions[action]
	return ok
}

var DelegationResourceTypes = map[string]struct{}{
	"storefront": {}, "product": {}, "post": {}, "order": {},
}

var DelegationAuditResults = map[string]struct{}{
	"PENDING": {}, "SUCCEEDED": {}, "FAILED": {}, "REPLAYED": {},
}
