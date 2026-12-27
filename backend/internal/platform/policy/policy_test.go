package policy

import (
	"regexp"
	"slices"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
)

var upperSnake = regexp.MustCompile(`^[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)*$`)

func TestValuesAreDistinctUpperSnakeCodes(t *testing.T) {
	values := Values()
	if len(values) != 17 {
		t.Fatalf("政策分類有 %d 個值，預期 17 個", len(values))
	}
	seen := map[Category]bool{}
	for _, v := range values {
		if !upperSnake.MatchString(string(v)) {
			t.Errorf("%q 不是 UPPER_SNAKE", v)
		}
		if seen[v] {
			t.Errorf("%q 重複", v)
		}
		seen[v] = true
	}
}

func TestSubsetsAreSubsetsOfValues(t *testing.T) {
	for name, c := range map[string]struct {
		subset []Category
		want   int
	}{
		"ReporterSelectable": {ReporterSelectable(), len(Values()) - len(Community()) - 1},
		"Assessable":         {Assessable(), len(Values()) - 1},
	} {
		for _, v := range c.subset {
			if !slices.Contains(Values(), v) {
				t.Errorf("%s 的 %q 不在 Values()", name, v)
			}
		}
		if len(c.subset) != c.want {
			t.Errorf("%s 有 %d 個值，預期 %d 個", name, len(c.subset), c.want)
		}
	}
}

func TestOtherIsOnlyForReportersAndPlatformAbuseOnlyForAssessment(t *testing.T) {
	if !slices.Contains(ReporterSelectable(), Other) || slices.Contains(Assessable(), Other) {
		t.Error("Other 只能在檢舉人的子集")
	}
	if slices.Contains(ReporterSelectable(), PlatformAbuse) || !slices.Contains(Assessable(), PlatformAbuse) {
		t.Error("PlatformAbuse 只能在平台判定與認定的子集")
	}
	for _, v := range Values() {
		if v == Other || v == PlatformAbuse || v.Community() {
			continue
		}
		if !slices.Contains(ReporterSelectable(), v) || !slices.Contains(Assessable(), v) {
			t.Errorf("%q 兩個入口都要接受", v)
		}
	}
}

func TestCommunityCategoriesAreNotReporterSelectable(t *testing.T) {
	if got := Community(); !slices.Equal(got, []Category{Spam, Harassment, Hate, SexualContent}) {
		t.Fatalf("Community() = %v", got)
	}
	for _, v := range Community() {
		if !slices.Contains(Values(), v) || slices.Contains(ReporterSelectable(), v) || !slices.Contains(Assessable(), v) {
			t.Errorf("%q 要在 Values() 與 Assessable()，不在 ReporterSelectable()", v)
		}
		if !slices.Contains(CommunityAssessable(), v) || !v.CommunityAssessable() || !v.Community() {
			t.Errorf("%q 要在社群內容的子集", v)
		}
	}
	if slices.Contains(CommunityAssessable(), Other) {
		t.Error("Other 不能在社群內容的子集")
	}
	for _, v := range Values() {
		if got, want := v.CommunityAssessable(), slices.Contains(CommunityAssessable(), v); got != want {
			t.Errorf("%q.CommunityAssessable() = %v，子集函式說 %v", v, got, want)
		}
	}
}

func TestMethodsAgreeWithTheSubsetFunctions(t *testing.T) {
	for _, v := range Values() {
		if got, want := v.ReporterSelectable(), slices.Contains(ReporterSelectable(), v); got != want {
			t.Errorf("%q.ReporterSelectable() = %v，子集函式說 %v", v, got, want)
		}
		if got, want := v.Assessable(), slices.Contains(Assessable(), v); got != want {
			t.Errorf("%q.Assessable() = %v，子集函式說 %v", v, got, want)
		}
	}
	for _, unknown := range []Category{"", "UNSPECIFIED", "UNAUTHORIZED_SALE", "food_safety"} {
		if unknown.ReporterSelectable() || unknown.Assessable() {
			t.Errorf("%q 不是政策分類，兩個入口都不能接受", unknown)
		}
	}
}

func TestFunctionsReturnFreshSlices(t *testing.T) {
	first := Values()
	first[0] = Other
	if Values()[0] != FoodSafety {
		t.Error("Values() 回傳了共用的切片")
	}
	subset := Assessable()
	subset[0] = Other
	if Assessable()[0] != FoodSafety {
		t.Error("Assessable() 回傳了共用的切片")
	}
}

func TestCommunityAssessableIsExplicit(t *testing.T) {
	want := []Category{
		MisleadingInfo, IPInfringement, Fraud, OffPlatformTrade, Privacy, Impersonation, PlatformAbuse,
		Spam, Harassment, Hate, SexualContent,
	}
	if got := CommunityAssessable(); !slices.Equal(got, want) {
		t.Fatalf("CommunityAssessable() = %v，預期 %v", got, want)
	}
	notForCommunity := []Category{FoodSafety, ProhibitedGoods, UnlicensedSale, FakeCertification, Counterfeit, Other}
	for _, v := range notForCommunity {
		if v.CommunityAssessable() || slices.Contains(CommunityAssessable(), v) {
			t.Errorf("%q 只對商品或賣家成立（或是 Other），不能在社群內容的子集", v)
		}
	}
	for _, v := range Values() {
		if in, out := slices.Contains(want, v), slices.Contains(notForCommunity, v); in == out {
			t.Errorf("%q 沒有明確歸類到社群內容的「可用」或「不可用」", v)
		}
	}
}

func TestStoreAssessableExcludesCommunity(t *testing.T) {
	want := []Category{
		FoodSafety, ProhibitedGoods, UnlicensedSale, MisleadingInfo, FakeCertification, Counterfeit, IPInfringement,
		Fraud, OffPlatformTrade, Privacy, Impersonation, PlatformAbuse,
	}
	if got := StoreAssessable(); !slices.Equal(got, want) {
		t.Fatalf("StoreAssessable() = %v，預期 %v", got, want)
	}
	for _, c := range []Category{Other, Spam, Harassment, Hate, SexualContent} {
		if c.StoreAssessable() || slices.Contains(StoreAssessable(), c) {
			t.Errorf("%q 不適用於店家層措施", c)
		}
	}
}

func TestApplicabilityTableIsExplicit(t *testing.T) {
	product := []Category{
		FoodSafety, ProhibitedGoods, UnlicensedSale, MisleadingInfo, FakeCertification, Counterfeit, IPInfringement,
		Fraud, OffPlatformTrade, Impersonation, Hate, SexualContent,
	}
	community := CommunityAssessable()
	storeLevel := []Category{
		FoodSafety, ProhibitedGoods, UnlicensedSale, MisleadingInfo, FakeCertification, Counterfeit, IPInfringement,
		Fraud, OffPlatformTrade, Privacy, Impersonation, PlatformAbuse,
	}
	kinds := contentkind.Subjects()
	if want := []contentkind.Kind{"POST", "COMMENT", "FORUM_ENTRY", "CHAT_MESSAGE", "REVIEW_REPLY", "PRODUCT", "REVIEW", "BUYER", "STORE"}; !slices.Equal(kinds, want) {
		t.Fatalf("Subjects() = %v，預期 %v", kinds, want)
	}
	for _, kind := range kinds {
		want := community
		if kind == contentkind.Product {
			want = product
		}
		if kind == contentkind.Store {
			want = storeLevel
		}
		if got := AppliesTo(kind); !slices.Equal(got, want) {
			t.Errorf("AppliesTo(%s) = %v，預期 %v", kind, got, want)
		}
		for _, category := range Values() {
			if got, expected := category.AppliesTo(kind), slices.Contains(want, category); got != expected {
				t.Errorf("%s.AppliesTo(%s) = %v，預期 %v", category, kind, got, expected)
			}
		}
	}
	if got := AppliesTo(contentkind.Kind("UNKNOWN")); len(got) != 0 {
		t.Errorf("未知種類的 AppliesTo = %v，預期空清單", got)
	}
	if Other.AppliesTo(contentkind.Product) {
		t.Error("OTHER 不適用於任何內容種類")
	}
}

func TestCommunityReporterSelectableIsExplicit(t *testing.T) {
	want := []Category{Spam, Harassment, Hate, SexualContent, MisleadingInfo, FoodSafety, Fraud, Other}
	got := CommunityReporterSelectable()
	if !slices.Equal(got, want) || len(got) != 8 {
		t.Fatalf("CommunityReporterSelectable() = %v，預期 %v", got, want)
	}
	for _, v := range Values() {
		if g, w := v.CommunityReporterSelectable(), slices.Contains(want, v); g != w {
			t.Errorf("%q.CommunityReporterSelectable() = %v，預期 %v", v, g, w)
		}
	}
	for _, v := range Community() {
		if v.ReporterSelectable() {
			t.Errorf("%q 是社群類別，店家通報的檢舉人不能選", v)
		}
		if !v.CommunityReporterSelectable() {
			t.Errorf("%q 是社群類別，社群檢舉的檢舉人要能選", v)
		}
	}
	if PlatformAbuse.CommunityReporterSelectable() {
		t.Error("PlatformAbuse 只給平台判定與認定")
	}
	for _, unknown := range []Category{"", "SEXUAL", "POLITICAL", "FAKE_NEWS"} {
		if unknown.CommunityReporterSelectable() {
			t.Errorf("%q 不是政策分類", unknown)
		}
	}
	got[0] = Other
	if CommunityReporterSelectable()[0] != Spam {
		t.Error("CommunityReporterSelectable() 回傳了共用的切片")
	}
}

func TestReporterSelectableIsExplicit(t *testing.T) {
	want := []Category{
		FoodSafety, ProhibitedGoods, UnlicensedSale, MisleadingInfo, FakeCertification, Counterfeit,
		IPInfringement, Fraud, OffPlatformTrade, Privacy, Impersonation, Other,
	}
	got := ReporterSelectable()
	if !slices.Equal(got, want) {
		t.Fatalf("ReporterSelectable() = %v，預期 %v", got, want)
	}
	for _, v := range got {
		if !slices.Contains(Values(), v) {
			t.Errorf("%q 不在 Values()", v)
		}
	}
	got[0] = Spam
	if ReporterSelectable()[0] != FoodSafety {
		t.Error("ReporterSelectable() 回傳了共用的切片")
	}
}

func TestGeneratedSelectableListsContainOnlyValidCategories(t *testing.T) {
	for name, list := range map[string][]Category{
		"seller.CreateReportRequest.category":     acceptedSellerCreateReportRequestCategory,
		"moderation.SubmitReportRequest.category": acceptedModerationSubmitReportRequestCategory,
	} {
		for _, v := range list {
			if v == "" || !slices.Contains(Values(), v) {
				t.Errorf("%s 的 %q 不是有效的 Category", name, v)
			}
		}
	}
}

func TestAppealPathsAreDistinctUpperSnakeCodes(t *testing.T) {
	seen := map[AppealPath]bool{}
	for _, p := range AppealPaths() {
		if !upperSnake.MatchString(string(p)) || seen[p] || !p.Valid() {
			t.Errorf("申訴途徑 %q 不合法或重複", p)
		}
		seen[p] = true
	}
	if AppealPath("").Valid() {
		t.Error("空字串不該是合法的申訴途徑")
	}
}
