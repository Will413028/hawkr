package slots

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/twaddr"
)

func ptr[T any](v T) *T { return &v }

func dest(town string) *Destination {
	t, ok := twaddr.TownByCode(town)
	if !ok {
		panic("unknown town " + town)
	}
	return &Destination{RegionCode: "TW", AdministrativeArea: t.CountyCode, Locality: t.Code}
}

var refNow = time.Date(2026, 8, 7, 0, 0, 0, 0, time.UTC)

func day(y int, m time.Month, d int) *time.Time {
	t := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return &t
}

func TestApplyParity(t *testing.T) {
	long := strings.Repeat("梨", MaxTextLen+50)
	truncated := strings.Repeat("梨", MaxTextLen)
	before80, _ := Set{}.Apply(Patch{Item: ptr("寶島梨禮盒"), Quantity: ptr(int64(50))}, refNow)
	beforeSet, _ := Set{}.Apply(Patch{Unit: ptr("SET")}, refNow)

	cases := []struct {
		name   string
		before Set
		patch  Patch
		want   Set
		reject []Rejection
	}{
		{"accepts valid patch", Set{},
			Patch{Item: ptr("寶島梨禮盒"), Quantity: ptr(int64(50)), Unit: ptr("BOX"), BudgetPerUnit: ptr(int64(800)), Destination: dest("63000020"), DeliveryDate: ptr("2026-08-20")},
			Set{Item: ptr("寶島梨禮盒"), Quantity: ptr(int32(50)), Unit: ptr("BOX"), BudgetPerUnit: ptr(int64(800)), BudgetCurrency: ptr("TWD"), Destination: dest("63000020"), DeliveryDate: day(2026, 8, 20)},
			nil},
		{"drops invalid fields, keeps valid ones", Set{},
			Patch{Item: ptr("寶島梨禮盒"), Quantity: ptr(int64(0)), Unit: ptr("打"), DeliveryDate: ptr("2026-08-01")},
			Set{Item: ptr("寶島梨禮盒")},
			[]Rejection{{Quantity, ReasonQuantityRange}, {Unit, ReasonUnitNotAllowed}, {DeliveryDate, ReasonDatePast}}},
		{"truncates overlong text by runes", Set{},
			Patch{Item: &long},
			Set{Item: &truncated},
			[]Rejection{{Item, ReasonTruncated}}},
		{"rejects date too far out", Set{},
			Patch{DeliveryDate: ptr("2028-01-01")},
			Set{},
			[]Rejection{{DeliveryDate, ReasonDateTooFar}}},
		{"preserves untouched fields", before80,
			Patch{Quantity: ptr(int64(80))},
			Set{Item: ptr("寶島梨禮盒"), Quantity: ptr(int32(80)), Unit: ptr("PIECE")},
			nil},
		{"normalizes delivery date with year", Set{},
			Patch{DeliveryDate: ptr("2026/8/20")},
			Set{DeliveryDate: day(2026, 8, 20)}, nil},
		{"missing year is rejected with its own reason", Set{},
			Patch{DeliveryDate: ptr("8/20")},
			Set{},
			[]Rejection{{DeliveryDate, ReasonDateMissingYear}}},
		{"golden request from flow 19", Set{},
			Patch{Item: ptr("寶島梨禮盒"), Quantity: ptr(int64(50)), BudgetPerUnit: ptr(int64(800)), Destination: dest("63000020"), DeliveryDate: ptr("8/20")},
			Set{Item: ptr("寶島梨禮盒"), Quantity: ptr(int32(50)), Unit: ptr("PIECE"), BudgetPerUnit: ptr(int64(800)), BudgetCurrency: ptr("TWD"), Destination: dest("63000020")},
			[]Rejection{{DeliveryDate, ReasonDateMissingYear}}},
		{"unit outside the closed set is rejected and not defaulted", Set{},
			Patch{Quantity: ptr(int64(3)), Unit: ptr("打")},
			Set{Quantity: ptr(int32(3))},
			[]Rejection{{Unit, ReasonUnitNotAllowed}}},
		{"an unlisted new unit clears the confirmed one", beforeSet,
			Patch{Unit: ptr("DOZEN")},
			Set{},
			[]Rejection{{Unit, ReasonUnitNotAllowed}}},
		{"fractional quantity is rejected, not rounded", Set{},
			Patch{FractionalQuantity: true, Unit: ptr("KILOGRAM")},
			Set{Unit: ptr("KILOGRAM")},
			[]Rejection{{Quantity, ReasonQuantityNotInteger}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, rejected := c.before.Apply(c.patch, refNow)
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("Apply = %+v, want %+v", got, c.want)
			}
			if !reflect.DeepEqual(rejected, c.reject) {
				t.Errorf("rejected = %v, want %v", rejected, c.reject)
			}
		})
	}
}

func TestApplyBounds(t *testing.T) {
	cases := []struct {
		name   string
		patch  Patch
		reject []Rejection
	}{
		{"quantity at lower bound", Patch{Quantity: ptr(int64(1))}, nil},
		{"quantity at upper bound", Patch{Quantity: ptr(int64(MaxQuantity))}, nil},
		{"quantity above upper bound", Patch{Quantity: ptr(int64(MaxQuantity + 1))}, []Rejection{{Quantity, ReasonQuantityRange}}},
		{"quantity beyond int32 is rejected, not wrapped", Patch{Quantity: ptr(int64(1) << 40)}, []Rejection{{Quantity, ReasonQuantityRange}}},
		{"budget zero", Patch{BudgetPerUnit: ptr(int64(0))}, []Rejection{{BudgetPerUnit, ReasonBudgetRange}}},
		{"budget at upper bound", Patch{BudgetPerUnit: ptr(int64(MaxBudgetPerUnit))}, nil},
		{"budget above upper bound", Patch{BudgetPerUnit: ptr(int64(MaxBudgetPerUnit + 1))}, []Rejection{{BudgetPerUnit, ReasonBudgetRange}}},
		{"unit is trimmed and upper-cased", Patch{Unit: ptr("  box ")}, nil},
		{"empty item is dropped", Patch{Item: ptr("   ")}, []Rejection{{Item, ReasonEmpty}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, rejected := Set{}.Apply(c.patch, refNow)
			if !reflect.DeepEqual(rejected, c.reject) {
				t.Errorf("rejected = %v, want %v", rejected, c.reject)
			}
		})
	}
	got, _ := Set{}.Apply(Patch{Unit: ptr("  box ")}, refNow)
	if got.Unit == nil || *got.Unit != "BOX" {
		t.Errorf("unit = %v, want BOX", got.Unit)
	}
}

func TestApplyDateBoundariesUseTaipeiCalendarDay(t *testing.T) {
	now := time.Date(2026, 8, 6, 18, 0, 0, 0, time.UTC)
	cases := []struct {
		date   string
		reject []Rejection
	}{
		{"2026-08-06", []Rejection{{DeliveryDate, ReasonDatePast}}},
		{"2026-08-07", nil},
		{"2027-08-07", nil},
		{"2027-08-08", []Rejection{{DeliveryDate, ReasonDateTooFar}}},
	}
	for _, c := range cases {
		_, rejected := Set{}.Apply(Patch{DeliveryDate: ptr(c.date)}, now)
		if !reflect.DeepEqual(rejected, c.reject) {
			t.Errorf("date %s: rejected = %v, want %v", c.date, rejected, c.reject)
		}
	}
}

func TestApplyTruncationLeavesNoTrailingSpace(t *testing.T) {
	in := strings.Repeat("a", MaxTextLen-1) + " b"
	got, rejected := Set{}.Apply(Patch{Item: &in}, refNow)
	if len(rejected) != 1 || rejected[0].Reason != ReasonTruncated {
		t.Fatalf("rejected = %v, want one TRUNCATED", rejected)
	}
	if want := strings.Repeat("a", MaxTextLen-1); *got.Item != want {
		t.Errorf("item = %q, want %q", *got.Item, want)
	}
}

func TestApplyItemChangeClearsResolution(t *testing.T) {
	res := Resolution{Kind: BuyerDescribed, Label: "小白菜"}
	base, rejected := Set{}.Apply(Patch{Item: ptr("青菜"), Resolution: &res}, refNow)
	if len(rejected) != 0 || base.Resolution == nil {
		t.Fatalf("setup: resolution = %v, rejected = %v", base.Resolution, rejected)
	}

	same, _ := base.Apply(Patch{Item: ptr("青菜")}, refNow)
	if same.Resolution == nil {
		t.Error("same item must keep the resolution")
	}
	bad, _ := base.Apply(Patch{Item: ptr("  ")}, refNow)
	if bad.Resolution == nil || *bad.Item != "青菜" {
		t.Error("a rejected item patch must not clear the resolution")
	}
	changed, _ := base.Apply(Patch{Item: ptr("高麗菜")}, refNow)
	if changed.Resolution != nil {
		t.Error("a changed item must clear the old resolution")
	}
	both, _ := base.Apply(Patch{Item: ptr("高麗菜"), Resolution: &Resolution{Kind: CategoryConfirmed, CategoryID: categoryID(7), Label: "高麗菜"}}, refNow)
	if both.Resolution == nil || both.Resolution.Label != "高麗菜" {
		t.Errorf("item and resolution in one patch: resolution = %v", both.Resolution)
	}
}

func TestApplyResolutionRules(t *testing.T) {
	cases := []struct {
		name   string
		before Set
		res    Resolution
		reject []Rejection
	}{
		{"no item to resolve", Set{}, Resolution{Kind: BuyerDescribed, Label: "x"}, []Rejection{{ItemResolution, ReasonResolutionNoItem}}},
		{"unknown kind", Set{Item: ptr("a")}, Resolution{Kind: "OTHER", Label: "x"}, []Rejection{{ItemResolution, ReasonResolutionUnknownKind}}},
		{"empty label", Set{Item: ptr("a")}, Resolution{Kind: CategoryConfirmed, CategoryID: categoryID(7), Label: " "}, []Rejection{{ItemResolution, ReasonResolutionNoLabel}}},
		{"valid", Set{Item: ptr("a")}, Resolution{Kind: CategoryConfirmed, CategoryID: categoryID(7), Label: "x"}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, rejected := c.before.Apply(Patch{Resolution: &c.res}, refNow)
			if !reflect.DeepEqual(rejected, c.reject) {
				t.Errorf("rejected = %v, want %v", rejected, c.reject)
			}
		})
	}
}

func TestMissingRequired(t *testing.T) {
	cases := []struct {
		name  string
		patch Patch
		want  []model.SlotKey
	}{
		{"nothing filled", Patch{}, []model.SlotKey{Item, DeliveryAddress, Quantity}},
		{"address missing", Patch{Item: ptr("梨"), Quantity: ptr(int64(50)), Unit: ptr("BOX")}, []model.SlotKey{DeliveryAddress}},
		{"quantity missing", Patch{Item: ptr("梨"), Destination: dest("63000020")}, []model.SlotKey{Quantity}},
		{"unit defaults with the quantity", Patch{Item: ptr("梨"), Quantity: ptr(int64(50)), Destination: dest("63000020")}, []model.SlotKey{}},
		{"unlisted unit is asked again", Patch{Item: ptr("梨"), Quantity: ptr(int64(3)), Unit: ptr("打"), Destination: dest("63000020")}, []model.SlotKey{Unit}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, _ := Set{}.Apply(c.patch, refNow)
			got := s.MissingRequired()
			if got == nil || !reflect.DeepEqual(got, c.want) {
				t.Errorf("MissingRequired = %#v, want %#v", got, c.want)
			}
		})
	}
}

func TestIsRequired(t *testing.T) {
	for _, k := range []model.SlotKey{Item, DeliveryAddress, Quantity, Unit} {
		if !IsRequired(k) {
			t.Errorf("%s should be required", k)
		}
	}
	for _, k := range []model.SlotKey{BudgetPerUnit, DeliveryDate, Spec, ItemResolution} {
		if IsRequired(k) {
			t.Errorf("%s should not be required", k)
		}
	}
}

func TestDestinationDisplayIsCountyAndTown(t *testing.T) {
	if got := dest("10018020").Display(); got != "新竹市北區" {
		t.Errorf("Display = %q", got)
	}
	free := Destination{RegionCode: "JP", AdministrativeArea: "Tokyo", Locality: "Minato"}
	if got := free.Display(); got != "TokyoMinato" {
		t.Errorf("Display = %q", got)
	}
}

func TestNormalizeDeliveryDate(t *testing.T) {
	for raw, want := range map[string]string{
		"2026/8/20": "2026-08-20", "2026/08/20": "2026-08-20", "2026年8月20日": "2026-08-20", "2026.8.20": "2026-08-20", "2026-08-20": "2026-08-20",
	} {
		if got, ok := normalizeDeliveryDate(raw); !ok || got != want {
			t.Errorf("normalizeDeliveryDate(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
	for _, raw := range []string{"8/20", "8月20日", "8-20"} {
		if _, ok := normalizeDeliveryDate(raw); ok {
			t.Errorf("normalizeDeliveryDate(%q) must not resolve", raw)
		}
	}
	if got := dateFormatReason("8/20"); got != ReasonDateMissingYear {
		t.Errorf("missing-year reason = %s", got)
	}
	if got := dateFormatReason("不是日期"); got != ReasonDateFormat {
		t.Errorf("format reason = %s", got)
	}
}

func TestRecordedThisTurn(t *testing.T) {
	apply := func(before Set, p Patch) Set {
		next, _ := before.Apply(p, refNow)
		return next
	}
	t.Run("empty patch", func(t *testing.T) {
		if got := RecordedThisTurn(Patch{}, Set{}, apply(Set{}, Patch{})); len(got) != 0 {
			t.Errorf("got %v", got)
		}
	})
	t.Run("system default is not recorded", func(t *testing.T) {
		p := Patch{Item: ptr("寶島梨禮盒")}
		got := RecordedThisTurn(p, Set{}, apply(Set{}, p))
		want := []Recorded{{Item, "寶島梨禮盒"}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})
	t.Run("fixed order, string, number, bool and date", func(t *testing.T) {
		p := Patch{Destination: dest("63000020"), Item: ptr("寶島梨禮盒"), Quantity: ptr(int64(50)), BudgetPerUnit: ptr(int64(800)), Spec: ptr("米白"), DeliveryDate: ptr("2026-08-20")}
		got := RecordedThisTurn(p, Set{}, apply(Set{}, p))
		want := []Recorded{{Item, "寶島梨禮盒"}, {Spec, "米白"}, {Quantity, "50"}, {Unit, "PIECE"}, {BudgetPerUnit, "800"}, {DeliveryAddress, "臺北市信義區"}, {DeliveryDate, "2026-08-20"}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})
	t.Run("rejected field excluded", func(t *testing.T) {
		p := Patch{Item: ptr("寶島梨禮盒"), Quantity: ptr(int64(0))}
		got := RecordedThisTurn(p, Set{}, apply(Set{}, p))
		if want := []Recorded{{Item, "寶島梨禮盒"}}; !reflect.DeepEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})
	t.Run("unchanged earlier fields are not repeated", func(t *testing.T) {
		first := apply(Set{}, Patch{Item: ptr("寶島梨禮盒")})
		p := Patch{Destination: dest("63000020")}
		got := RecordedThisTurn(p, first, apply(first, p))
		if want := []Recorded{{DeliveryAddress, "臺北市信義區"}}; !reflect.DeepEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})
	t.Run("correction reappears", func(t *testing.T) {
		first := apply(Set{}, Patch{Destination: dest("63000030")})
		p := Patch{Destination: dest("63000020")}
		got := RecordedThisTurn(p, first, apply(first, p))
		if want := []Recorded{{DeliveryAddress, "臺北市信義區"}}; !reflect.DeepEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})
	t.Run("truncated but adopted field is recorded with the truncated value", func(t *testing.T) {
		p := Patch{Item: ptr(strings.Repeat("寶", 205))}
		got := RecordedThisTurn(p, Set{}, apply(Set{}, p))
		if want := []Recorded{{Item, strings.Repeat("寶", 200)}}; !reflect.DeepEqual(got, want) {
			t.Errorf("got %v", got)
		}
	})
	t.Run("fully discarded field is not recorded", func(t *testing.T) {
		p := Patch{Item: ptr("")}
		if got := RecordedThisTurn(p, Set{}, apply(Set{}, p)); len(got) != 0 {
			t.Errorf("got %v", got)
		}
	})
	t.Run("nil next value does not panic", func(t *testing.T) {
		cur := Set{Quantity: ptr(int32(50)), BudgetPerUnit: ptr(int64(800)), DeliveryDate: day(2026, 9, 1)}
		p := Patch{Quantity: ptr(int64(60)), BudgetPerUnit: ptr(int64(900)), DeliveryDate: ptr("2026-09-02")}
		if got := RecordedThisTurn(p, cur, Set{}); len(got) != 0 {
			t.Errorf("got %v", got)
		}
	})
	t.Run("item resolution is recorded when the server sets it", func(t *testing.T) {
		first := apply(Set{}, Patch{Item: ptr("青菜")})
		p := Patch{Resolution: &Resolution{Kind: CategoryConfirmed, CategoryID: categoryID(7), Label: "小白菜"}}
		got := RecordedThisTurn(p, first, apply(first, p))
		if want := []Recorded{{ItemResolution, "小白菜"}}; !reflect.DeepEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})
}

func TestApplyRejectedItemRejectsItsResolution(t *testing.T) {
	res := Resolution{Kind: CategoryConfirmed, CategoryID: categoryID(7), Label: "高麗菜"}
	base, _ := Set{}.Apply(Patch{Item: ptr("青菜")}, refNow)
	got, rejected := base.Apply(Patch{Item: ptr("  "), Resolution: &res}, refNow)
	want := []Rejection{{Item, ReasonEmpty}, {ItemResolution, ReasonResolutionNoItem}}
	if !reflect.DeepEqual(rejected, want) {
		t.Errorf("rejected = %v, want %v", rejected, want)
	}
	if got.Resolution != nil || *got.Item != "青菜" {
		t.Errorf("resolution = %v, item = %v; the resolution must not attach to the old item", got.Resolution, got.Item)
	}
}

func TestMonthDayOutOfRangeIsAFormatError(t *testing.T) {
	for raw, want := range map[string]Reason{
		"8/20": ReasonDateMissingYear, "12月31日": ReasonDateMissingYear, "13/5": ReasonDateFormat,
		"0/5": ReasonDateFormat, "8/32": ReasonDateFormat, "8/0": ReasonDateFormat,
	} {
		_, rejected := Set{}.Apply(Patch{DeliveryDate: ptr(raw)}, refNow)
		if len(rejected) != 1 || rejected[0].Reason != want {
			t.Errorf("%q: rejected = %v, want %s", raw, rejected, want)
		}
	}
}

func TestEveryUnitIsAccepted(t *testing.T) {
	for _, u := range []string{"PIECE", "SET", "BOX", "PACK", "PAIR", "KILOGRAM", "METER"} {
		got, rejected := Set{}.Apply(Patch{Quantity: ptr(int64(2)), Unit: ptr(u)}, refNow)
		if len(rejected) != 0 || got.Unit == nil || *got.Unit != u {
			t.Errorf("%s：unit = %v，rejected = %v", u, got.Unit, rejected)
		}
	}
}

func TestUnitDefaultsOnlyWhenTheQuantityIsFirstStated(t *testing.T) {
	without, _ := Set{}.Apply(Patch{Item: ptr("帆布袋")}, refNow)
	if without.Unit != nil {
		t.Fatalf("還沒說數量時不補單位：%q", *without.Unit)
	}
	stated, _ := without.Apply(Patch{Quantity: ptr(int64(50))}, refNow)
	if stated.Unit == nil || *stated.Unit != "PIECE" {
		t.Fatalf("說了數量沒說單位要是 PIECE：%v", stated.Unit)
	}
	rejected, _ := stated.Apply(Patch{Unit: ptr("打")}, refNow)
	later, _ := rejected.Apply(Patch{Quantity: ptr(int64(3))}, refNow)
	if later.Unit != nil {
		t.Fatalf("清單外的單位之後不能自己補成 PIECE：%q", *later.Unit)
	}
}

func TestApplyClearsTheSpecWhenTheItemChanges(t *testing.T) {
	before := Set{Item: ptr("帆布袋"), Spec: ptr("米白色")}
	changed, _ := before.Apply(Patch{Item: ptr("辦公椅")}, refNow)
	if changed.Spec != nil {
		t.Fatalf("換品項要清掉舊規格：%q", *changed.Spec)
	}
	restated, _ := before.Apply(Patch{Item: ptr("辦公椅"), Spec: ptr("黑色")}, refNow)
	if restated.Spec == nil || *restated.Spec != "黑色" {
		t.Fatalf("同一句帶了新品項的規格要留下：%v", restated.Spec)
	}
	same, _ := before.Apply(Patch{Item: ptr("帆布袋")}, refNow)
	first, _ := Set{Spec: ptr("米白色")}.Apply(Patch{Item: ptr("帆布袋")}, refNow)
	if same.Spec == nil || first.Spec == nil {
		t.Fatalf("品項沒換時規格要保留：%v %v", same.Spec, first.Spec)
	}
}

func TestUnitIsNotDefaultedOnceAnyUnitWasMentioned(t *testing.T) {
	got, _ := Set{UnitMentioned: true}.Apply(Patch{Quantity: ptr(int64(3))}, refNow)
	if got.Unit != nil {
		t.Fatalf("提過單位之後不能自己補成 PIECE：%q", *got.Unit)
	}
}

func TestApplyBoundsTheSpecByItsOwnLimit(t *testing.T) {
	long := strings.Repeat("色", MaxSpecLen+1)
	got, rejected := Set{}.Apply(Patch{Spec: &long}, refNow)
	if !reflect.DeepEqual(rejected, []Rejection{{Spec, ReasonTruncated}}) || got.Spec == nil || *got.Spec != strings.Repeat("色", MaxSpecLen) {
		t.Errorf("spec 超過 %d 字要截斷：%v", MaxSpecLen, rejected)
	}
}

func TestApplyStampsTheDeliveryRegionCurrencyOnlyWhenABudgetIsAccepted(t *testing.T) {
	now := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	withBudget, _ := Set{}.Apply(Patch{BudgetPerUnit: ptr(int64(800))}, now)
	if withBudget.BudgetCurrency == nil || *withBudget.BudgetCurrency != model.BuyerCurrency() || *withBudget.BudgetCurrency != "TWD" {
		t.Fatalf("接受預算時要補送貨地的幣別：%v", withBudget.BudgetCurrency)
	}
	for name, patch := range map[string]Patch{"沒有預算": {Item: ptr("梨")}, "預算被拒": {BudgetPerUnit: ptr(int64(0))}} {
		out, _ := Set{}.Apply(patch, now)
		if out.BudgetCurrency != nil {
			t.Errorf("%s：不該有幣別：%q", name, *out.BudgetCurrency)
		}
	}
	kept, _ := withBudget.Apply(Patch{Item: ptr("梨")}, now)
	if kept.BudgetCurrency == nil || *kept.BudgetCurrency != "TWD" {
		t.Fatalf("沒有改預算時幣別跟著保留：%v", kept.BudgetCurrency)
	}
}

func TestApplyItemChangeClearsSpecAndReferenceImages(t *testing.T) {
	images := []ids.ReferenceImageID{ids.New[ids.ReferenceImageID](uuid.NewV7)}
	base, _ := Set{}.Apply(Patch{Item: ptr("帆布袋"), Spec: ptr("米白"), Images: &images}, refNow)
	if base.Spec == nil || len(base.Images) != 1 {
		t.Fatalf("setup: spec = %v, images = %v", base.Spec, base.Images)
	}
	same, _ := base.Apply(Patch{Item: ptr("帆布袋")}, refNow)
	if len(same.Images) != 1 {
		t.Error("same item must keep the reference images")
	}
	changed, _ := base.Apply(Patch{Item: ptr("馬克杯")}, refNow)
	if changed.Spec != nil || len(changed.Images) != 0 {
		t.Errorf("a changed item must clear spec and reference images: %v %v", changed.Spec, changed.Images)
	}
}
