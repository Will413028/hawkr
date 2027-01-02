package measure

import (
	"bytes"
	"fmt"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func numberedIDs(n int) []uuid.UUID {
	out := make([]uuid.UUID, n)
	for i := range out {
		out[i] = uuid.MustParse(fmt.Sprintf("0190a000-0000-7000-8000-%012x", i+1))
	}
	return out
}

func violationInput(finding *sanction.NewFinding, cited ...uuid.UUID) sanction.CreateMeasureInput {
	return sanction.CreateMeasureInput{
		AdminID: idfixture.Admin(7), StoreID: idfixture.Store(100), Kind: sanction.MeasureWarning, Statement: "商品頁宣稱有機", Note: "客服轉來兩筆檢舉",
		Violation: &sanction.ViolationBasis{Finding: finding, CitedFindingIDs: cited},
	}
}

func newFinding() *sanction.NewFinding {
	return &sanction.NewFinding{Category: policy.Fraud, Severity: sanction.SeverityHigh}
}

func terminationInput(cited ...uuid.UUID) sanction.CreateMeasureInput {
	return sanction.CreateMeasureInput{
		AdminID: idfixture.Admin(7), StoreID: idfixture.Store(100), Kind: sanction.MeasureTermination, Statement: "未改善", Note: "內部",
		Termination: &sanction.TerminationBasis{
			Ground:    seller.GroundMaterialBreach,
			Violation: &sanction.ViolationBasis{CitedFindingIDs: cited},
		},
	}
}

func permutations(in []uuid.UUID) [][]uuid.UUID {
	if len(in) <= 1 {
		return [][]uuid.UUID{slices.Clone(in)}
	}
	var out [][]uuid.UUID
	for i := range in {
		rest := slices.Concat(in[:i:i], in[i+1:])
		for _, p := range permutations(rest) {
			out = append(out, append([]uuid.UUID{in[i]}, p...))
		}
	}
	return out
}

func TestRequestHashIgnoresTheOrderOfCitedFindingsWithANewFinding(t *testing.T) {
	f := numberedIDs(4)
	want := requestHash(violationInput(newFinding(), f[0], f[1], f[2]))
	for _, p := range permutations(f[:3]) {
		if got := requestHash(violationInput(newFinding(), p...)); !bytes.Equal(got, want) {
			t.Errorf("引用的認定 %v 的 hash 應與升序相同", p)
		}
	}
	for name, other := range map[string][]uuid.UUID{
		"少一筆":  {f[0], f[1]},
		"換一筆":  {f[0], f[1], f[3]},
		"沒有引用": nil,
	} {
		if bytes.Equal(requestHash(violationInput(newFinding(), other...)), want) {
			t.Errorf("%s：不同的引用組合不能有相同的 hash", name)
		}
	}
}

func TestRequestHashIgnoresTheOrderOfCitedFindingsWithoutANewFinding(t *testing.T) {
	f := numberedIDs(4)
	inputs := map[string]func(cited ...uuid.UUID) sanction.CreateMeasureInput{
		"重大違約的終止合作":  terminationInput,
		"只引用既有認定的警告": func(cited ...uuid.UUID) sanction.CreateMeasureInput { return violationInput(nil, cited...) },
	}
	for name, build := range inputs {
		want := requestHash(build(f[0], f[1], f[2]))
		for _, p := range permutations(f[:3]) {
			if got := requestHash(build(p...)); !bytes.Equal(got, want) {
				t.Errorf("%s：引用的認定 %v 的 hash 應與升序相同（包含換了第一筆的排列）", name, p)
			}
		}
		for other, set := range map[string][]uuid.UUID{
			"少一筆": {f[0], f[1]},
			"換一筆": {f[0], f[1], f[3]},
			"多一筆": {f[0], f[1], f[2], f[3]},
		} {
			if bytes.Equal(requestHash(build(set...)), want) {
				t.Errorf("%s：%s，不同的引用組合不能有相同的 hash", name, other)
			}
		}
	}
	if bytes.Equal(requestHash(violationInput(nil, f[0])), requestHash(violationInput(newFinding(), f[0]))) {
		t.Error("有沒有新的認定要反映在 hash")
	}
}

func TestRequestHashDoesNotReorderTheCallersLists(t *testing.T) {
	r := numberedIDs(3)
	reversed := []uuid.UUID{r[2], r[1], r[0]}
	cited := slices.Clone(reversed)
	requestHash(violationInput(newFinding(), cited...))
	requestHash(terminationInput(cited...))
	if !slices.Equal(cited, reversed) {
		t.Fatalf("輸入被改動：cited=%v", cited)
	}
}

func TestRequestHashIgnoresTheOrderOfChosenImagesAndSeparatesNoneFromAbsent(t *testing.T) {
	a := numberedIDs(3)
	input := func(choice *contentaction.ImageChoice) sanction.CreateMeasureInput {
		in := violationInput(newFinding())
		in.Takedown = &sanction.ContentTakedown{Contents: []sanction.TakedownContent{{
			ContentRef: contentkind.ContentRef{Kind: contentkind.Product, ID: a[0]}, SeenIdentity: "identity", Images: choice,
		}}}
		return in
	}
	want := requestHash(input(&contentaction.ImageChoice{AssetIDs: []ids.AssetID{ids.From[ids.AssetID](a[1]), ids.From[ids.AssetID](a[2])}}))
	if !bytes.Equal(requestHash(input(&contentaction.ImageChoice{AssetIDs: []ids.AssetID{ids.From[ids.AssetID](a[2]), ids.From[ids.AssetID](a[1])}})), want) {
		t.Error("選圖順序不能影響 hash")
	}
	if bytes.Equal(requestHash(input(&contentaction.ImageChoice{AssetIDs: []ids.AssetID{ids.From[ids.AssetID](a[1])}})), want) {
		t.Error("不同的選擇不能有相同的 hash")
	}
	if bytes.Equal(requestHash(input(&contentaction.ImageChoice{})), requestHash(input(nil))) {
		t.Error("「沒有違規圖片」與沒帶選擇不能有相同的 hash")
	}
}

func TestRequestHashStillSeparatesEveryOtherField(t *testing.T) {
	base := violationInput(newFinding())
	want := requestHash(base)
	if !bytes.Equal(requestHash(base), want) {
		t.Fatal("同一份輸入的 hash 要穩定")
	}
	end := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	changes := map[string]func(in *sanction.CreateMeasureInput){
		"案件":     func(in *sanction.CreateMeasureInput) { in.CaseID = new(ids.From[ids.CaseID](numberedIDs(1)[0])) },
		"店家":     func(in *sanction.CreateMeasureInput) { in.StoreID = idfixture.Store(101) },
		"種類":     func(in *sanction.CreateMeasureInput) { in.Kind = sanction.MeasureSuspension },
		"給賣家的理由": func(in *sanction.CreateMeasureInput) { in.Statement = "別的理由" },
		"內部註記":   func(in *sanction.CreateMeasureInput) { in.Note = "別的註記" },
		"結束時間":   func(in *sanction.CreateMeasureInput) { in.EndsAt = &end },
		"類別":     func(in *sanction.CreateMeasureInput) { in.Violation.Finding.Category = policy.Counterfeit },
		"嚴重度":    func(in *sanction.CreateMeasureInput) { in.Violation.Finding.Severity = sanction.SeverityLow },
	}
	for name, change := range changes {
		in := violationInput(newFinding())
		change(&in)
		if bytes.Equal(requestHash(in), want) {
			t.Errorf("%s：改了之後 hash 必須不同", name)
		}
	}
}
