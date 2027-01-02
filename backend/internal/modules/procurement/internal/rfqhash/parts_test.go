package rfqhash

import (
	"testing"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func ptr[T any](v T) *T { return &v }

func audienceBase() AudienceInput {
	return AudienceInput{SchemaVersion: SchemaV3, StoreIDs: []ids.StoreID{idfixture.Store(7), idfixture.Store(3)}}
}

func sellerBase() SellerFacingInput {
	return SellerFacingInput{
		SchemaVersion: SchemaV3, Item: "外套", ItemLabel: "冬季外套", Quantity: ptr(int32(3)), Spec: "黑色 L", Unit: ptr("PIECE"),
		DeliveryArea: DeliveryArea{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000020"}, DeliveryDate: ptr("2026-12-01"), ResponseDeadline: ptr("2026-11-30"), BuyerNote: "請盡快",
		Range: SellerRange{Currency: "TWD", LowerBoundAmount: 400, UpperBoundAmount: 600},
	}
}

func TestPartsAreDeterministicAndPinned(t *testing.T) {
	for name, tc := range map[string]struct {
		got    func() (string, error)
		golden string
	}{
		"audience": {func() (string, error) { return Audience(audienceBase()) }, "38c843571d33b993a81702658a34077964a1101b2e2737348aa09ed0bc398e43"},
		"seller":   {func() (string, error) { return SellerFacing(sellerBase()) }, "0b87a4b7edf16062d7059c5a7c1729814f23c23b8e8ddc43828a262e12a16b2b"},
	} {
		a, err := tc.got()
		if err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		if b, _ := tc.got(); a != b || len(a) != 64 {
			t.Fatalf("%s：同輸入要同 hash：%q %q", name, a, b)
		}
		if a != tc.golden {
			t.Errorf("%s：golden 變了：%s", name, a)
		}
	}
}

func TestPartsRejectUnknownSchemaVersions(t *testing.T) {
	for _, v := range []string{"", "v0", "v2", "V3"} {
		a, s := audienceBase(), sellerBase()
		a.SchemaVersion, s.SchemaVersion = v, v
		if got, err := Audience(a); err == nil {
			t.Errorf("Audience %q 要回錯誤，得到 %s", v, got)
		}
		if got, err := SellerFacing(s); err == nil {
			t.Errorf("SellerFacing %q 要回錯誤，得到 %s", v, got)
		}
	}
}

func TestEveryAudienceFieldChangesTheHash(t *testing.T) {
	want, _ := Audience(audienceBase())
	for name, f := range map[string]func(*AudienceInput){
		"order":     func(i *AudienceInput) { i.StoreIDs = []ids.StoreID{idfixture.Store(3), idfixture.Store(7)} },
		"one fewer": func(i *AudienceInput) { i.StoreIDs = []ids.StoreID{idfixture.Store(7)} },
		"one more": func(i *AudienceInput) {
			i.StoreIDs = []ids.StoreID{idfixture.Store(7), idfixture.Store(3), idfixture.Store(9)}
		},
		"another store": func(i *AudienceInput) { i.StoreIDs = []ids.StoreID{idfixture.Store(7), idfixture.Store(4)} },
	} {
		in := audienceBase()
		f(&in)
		if got, _ := Audience(in); got == want {
			t.Errorf("改 %s，hash 沒變", name)
		}
	}
	empty, nilIDs := audienceBase(), audienceBase()
	empty.StoreIDs, nilIDs.StoreIDs = []ids.StoreID{}, nil
	a, _ := Audience(empty)
	b, _ := Audience(nilIDs)
	if a != b {
		t.Error("沒有對象時 nil 與空 slice 要同 hash")
	}
}

func TestEverySellerFacingFieldChangesTheHash(t *testing.T) {
	want, _ := SellerFacing(sellerBase())
	for name, f := range map[string]func(*SellerFacingInput){
		"item":     func(i *SellerFacingInput) { i.Item = "x" },
		"label":    func(i *SellerFacingInput) { i.ItemLabel = "x" },
		"quantity": func(i *SellerFacingInput) { i.Quantity = ptr(int32(4)) },
		"unit":     func(i *SellerFacingInput) { i.Unit = nil },
		"spec":     func(i *SellerFacingInput) { i.Spec = "x" },
		"images": func(i *SellerFacingInput) {
			i.ReferenceImageIDs = []ids.ReferenceImageID{ids.New[ids.ReferenceImageID](uuid.NewV7)}
		},
		"exact":    func(i *SellerFacingInput) { i.ExactMatchRequired = true },
		"region":   func(i *SellerFacingInput) { i.DeliveryArea.RegionCode = "x" },
		"area":     func(i *SellerFacingInput) { i.DeliveryArea.AdministrativeArea = "x" },
		"locality": func(i *SellerFacingInput) { i.DeliveryArea.Locality = "x" },
		"date":     func(i *SellerFacingInput) { i.DeliveryDate = ptr("2026-12-02") },
		"deadline": func(i *SellerFacingInput) { i.ResponseDeadline = nil },
		"note":     func(i *SellerFacingInput) { i.BuyerNote = "x" },
		"currency": func(i *SellerFacingInput) { i.Range.Currency = "USD" },
		"lower":    func(i *SellerFacingInput) { i.Range.LowerBoundAmount++ },
		"upper":    func(i *SellerFacingInput) { i.Range.UpperBoundAmount++ },
	} {
		in := sellerBase()
		f(&in)
		if got, _ := SellerFacing(in); got == want {
			t.Errorf("改 %s，hash 沒變", name)
		}
	}
}

func TestHashKindsDoNotCollide(t *testing.T) {
	a, _ := Audience(audienceBase())
	s, _ := SellerFacing(sellerBase())
	if a == s {
		t.Fatalf("不同種的 hash 撞了：%s", a)
	}
}

func TestReferenceImageOrderChangesTheSellerHash(t *testing.T) {
	a, b := ids.New[ids.ReferenceImageID](uuid.NewV7), ids.New[ids.ReferenceImageID](uuid.NewV7)
	first, second := sellerBase(), sellerBase()
	first.ReferenceImageIDs, second.ReferenceImageIDs = []ids.ReferenceImageID{a, b}, []ids.ReferenceImageID{b, a}
	x, _ := SellerFacing(first)
	y, _ := SellerFacing(second)
	if x == y {
		t.Fatalf("換順序 hash 沒變：%s", x)
	}
}
