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
