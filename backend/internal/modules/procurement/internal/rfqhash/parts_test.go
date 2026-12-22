package rfqhash

import "testing"

func ptr[T any](v T) *T { return &v }

func audienceBase() AudienceInput {
	return AudienceInput{SchemaVersion: SchemaV2, StoreIDs: []int64{7, 3}}
}

func sellerBase() SellerFacingInput {
	return SellerFacingInput{
		SchemaVersion: SchemaV2, Item: "外套", ItemLabel: "冬季外套", Quantity: ptr(int32(3)), Unit: ptr("KG"), Packaging: ptr("箱"),
		DeliveryArea: DeliveryArea{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000020"}, DeliveryDate: ptr("2026-12-01"), ResponseDeadline: ptr("2026-11-30"), BuyerNote: "請盡快",
		Range: SellerRange{BasisQuantity: 1, BasisUnit: "KG", Currency: "TWD", LowerBoundAmount: 400, UpperBoundAmount: 600},
	}
}

func TestPartsAreDeterministicAndPinned(t *testing.T) {
	for name, tc := range map[string]struct {
		got    func() (string, error)
		golden string
	}{
		"audience": {func() (string, error) { return Audience(audienceBase()) }, "bf2e0e61a1b0faff0b60978ca0fefe5a55a469946bcebf89a958de86402d273d"},
		"seller":   {func() (string, error) { return SellerFacing(sellerBase()) }, "2df9656937b924e9f019002666ff310fa033916b30e1c9842673b32f66c0843e"},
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
	for _, v := range []string{"", "v0", "v1", "V2"} {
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
		"order":         func(i *AudienceInput) { i.StoreIDs = []int64{3, 7} },
		"one fewer":     func(i *AudienceInput) { i.StoreIDs = []int64{7} },
		"one more":      func(i *AudienceInput) { i.StoreIDs = []int64{7, 3, 9} },
		"another store": func(i *AudienceInput) { i.StoreIDs = []int64{7, 4} },
	} {
		in := audienceBase()
		f(&in)
		if got, _ := Audience(in); got == want {
			t.Errorf("改 %s，hash 沒變", name)
		}
	}
	empty, nilIDs := audienceBase(), audienceBase()
	empty.StoreIDs, nilIDs.StoreIDs = []int64{}, nil
	a, _ := Audience(empty)
	b, _ := Audience(nilIDs)
	if a != b {
		t.Error("沒有對象時 nil 與空 slice 要同 hash")
	}
}

func TestEverySellerFacingFieldChangesTheHash(t *testing.T) {
	want, _ := SellerFacing(sellerBase())
	for name, f := range map[string]func(*SellerFacingInput){
		"item":      func(i *SellerFacingInput) { i.Item = "x" },
		"label":     func(i *SellerFacingInput) { i.ItemLabel = "x" },
		"quantity":  func(i *SellerFacingInput) { i.Quantity = ptr(int32(4)) },
		"unit":      func(i *SellerFacingInput) { i.Unit = nil },
		"packaging": func(i *SellerFacingInput) { i.Packaging = ptr("x") },
		"region":    func(i *SellerFacingInput) { i.DeliveryArea.RegionCode = "x" },
		"area":      func(i *SellerFacingInput) { i.DeliveryArea.AdministrativeArea = "x" },
		"locality":  func(i *SellerFacingInput) { i.DeliveryArea.Locality = "x" },
		"date":      func(i *SellerFacingInput) { i.DeliveryDate = ptr("2026-12-02") },
		"deadline":  func(i *SellerFacingInput) { i.ResponseDeadline = nil },
		"note":      func(i *SellerFacingInput) { i.BuyerNote = "x" },
		"basis q":   func(i *SellerFacingInput) { i.Range.BasisQuantity = 1000 },
		"basis u":   func(i *SellerFacingInput) { i.Range.BasisUnit = "x" },
		"currency":  func(i *SellerFacingInput) { i.Range.Currency = "USD" },
		"lower":     func(i *SellerFacingInput) { i.Range.LowerBoundAmount++ },
		"upper":     func(i *SellerFacingInput) { i.Range.UpperBoundAmount++ },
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
