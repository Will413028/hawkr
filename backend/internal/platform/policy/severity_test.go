package policy

import (
	"slices"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
)

func TestDefaultSeverityAndResponseLimitFollowTheCaseRules(t *testing.T) {
	const hour = time.Hour
	want := map[Category]struct {
		severity Severity
		limit    time.Duration
	}{
		FoodSafety:        {SeverityCritical, 4 * hour},
		ProhibitedGoods:   {SeverityHigh, 72 * hour},
		UnlicensedSale:    {SeverityHigh, 72 * hour},
		FakeCertification: {SeverityHigh, 72 * hour},
		Fraud:             {SeverityHigh, 72 * hour},
		Privacy:           {SeverityHigh, 72 * hour},
		SexualContent:     {SeverityHigh, 72 * hour},
		Harassment:        {SeverityHigh, 72 * hour},
		Hate:              {SeverityHigh, 72 * hour},
		IPInfringement:    {SeverityMedium, 168 * hour},
		Counterfeit:       {SeverityMedium, 168 * hour},
		Impersonation:     {SeverityMedium, 168 * hour},
		MisleadingInfo:    {SeverityMedium, 168 * hour},
		OffPlatformTrade:  {SeverityLow, 336 * hour},
		Spam:              {SeverityLow, 336 * hour},
		Other:             {SeverityLow, 336 * hour},
	}
	for _, category := range Values() {
		expected, listed := want[category]
		if !listed && category != PlatformAbuse {
			t.Errorf("%q 沒有列在對照表", category)
		}
		severity, ok := category.DefaultSeverity()
		if severity != expected.severity || ok != listed {
			t.Errorf("%q.DefaultSeverity() = %q, %v，預期 %q, %v", category, severity, ok, expected.severity, listed)
		}
		limit, ok := category.ResponseLimit()
		if limit != expected.limit || ok != listed {
			t.Errorf("%q.ResponseLimit() = %v, %v，預期 %v, %v", category, limit, ok, expected.limit, listed)
		}
	}
}

func TestSeverityResponseLimit(t *testing.T) {
	want := map[Severity]time.Duration{
		SeverityCritical: 24 * time.Hour, SeverityHigh: 72 * time.Hour,
		SeverityMedium: 168 * time.Hour, SeverityLow: 336 * time.Hour,
	}
	for _, severity := range SeverityValues() {
		if got, ok := severity.ResponseLimit(); !ok || got != want[severity] {
			t.Errorf("%s.ResponseLimit() = %v, %v，預期 %v", severity, got, ok, want[severity])
		}
	}
	if got, ok := Severity("").ResponseLimit(); ok || got != 0 {
		t.Errorf("空嚴重度的時限 = %v, %v", got, ok)
	}
}

func TestReporterSelectableForDerivesFromApplicability(t *testing.T) {
	for _, kind := range contentkind.Subjects() {
		got := ReporterSelectableFor(kind)
		for _, category := range Values() {
			want := category == Other || category != PlatformAbuse && category.AppliesTo(kind)
			if slices.Contains(got, category) != want {
				t.Errorf("ReporterSelectableFor(%s) 含 %s = %v，預期 %v", kind, category, !want, want)
			}
		}
		foodSafety := kind == contentkind.Product || kind == contentkind.Store
		if slices.Contains(got, FoodSafety) != foodSafety {
			t.Errorf("食安在 %s 的可檢舉類別 = %v，預期 %v", kind, !foodSafety, foodSafety)
		}
	}
	if got := ReporterSelectableFor(contentkind.Kind("UNKNOWN")); len(got) != 0 {
		t.Errorf("未知對象的可檢舉類別 = %v", got)
	}
}
