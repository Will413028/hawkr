package rfq

import (
	"errors"
	"testing"
	"time"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/rfqhash"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func ptr[T any](v T) *T { return &v }

var day = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

func revisionRow() store.ProcurementRequestRevision {
	return store.ProcurementRequestRevision{
		ID: ids.New[ids.RequestRevisionID](uuid.NewV7), Item: ptr("帆布袋"), ItemResolutionLabel: ptr("帆布袋"), Quantity: ptr(int32(3)), Unit: ptr("PIECE"), Spec: ptr("米白"), BudgetPerUnit: ptr(int64(90)),
		RegionCode: ptr("TW"), AdministrativeArea: ptr("63000"), Locality: ptr("63000020"), DeliveryDate: ptr(day),
	}
}

func approvalRow() store.ProcurementRfqPublicationApproval {
	return store.ProcurementRfqPublicationApproval{
		ID: ids.New[ids.PublicationApprovalID](uuid.NewV7), SchemaVersion: rfqhash.SchemaV3,
		RangeLowerAmount: 100, RangeUpperAmount: 200, BuyerNote: "請盡快", ResponseDeadline: day.AddDate(0, 0, -3),
	}
}

func TestAssembledSellerHashCoversEveryApprovalAndRevisionField(t *testing.T) {
	base, err := assemble(approvalRow(), revisionRow(), compiled{})
	if err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*store.ProcurementRfqPublicationApproval, *store.ProcurementRequestRevision){
		"approval lower": func(a *store.ProcurementRfqPublicationApproval, _ *store.ProcurementRequestRevision) {
			a.RangeLowerAmount++
		},
		"approval upper": func(a *store.ProcurementRfqPublicationApproval, _ *store.ProcurementRequestRevision) {
			a.RangeUpperAmount++
		},
		"approval note": func(a *store.ProcurementRfqPublicationApproval, _ *store.ProcurementRequestRevision) {
			a.BuyerNote = "x"
		},
		"approval exact match": func(a *store.ProcurementRfqPublicationApproval, _ *store.ProcurementRequestRevision) {
			a.ExactMatchRequired = true
		},
		"approval deadline": func(a *store.ProcurementRfqPublicationApproval, _ *store.ProcurementRequestRevision) {
			a.ResponseDeadline = day
		},
		"revision item": func(_ *store.ProcurementRfqPublicationApproval, r *store.ProcurementRequestRevision) {
			r.Item = ptr("x")
		},
		"revision label": func(_ *store.ProcurementRfqPublicationApproval, r *store.ProcurementRequestRevision) {
			r.ItemResolutionLabel = ptr("x")
		},
		"revision quantity": func(_ *store.ProcurementRfqPublicationApproval, r *store.ProcurementRequestRevision) {
			r.Quantity = ptr(int32(4))
		},
		"revision unit": func(_ *store.ProcurementRfqPublicationApproval, r *store.ProcurementRequestRevision) {
			r.Unit = ptr("SET")
		},
		"revision images": func(_ *store.ProcurementRfqPublicationApproval, r *store.ProcurementRequestRevision) {
			r.ReferenceImageIds = []ids.ReferenceImageID{ids.New[ids.ReferenceImageID](uuid.NewV7)}
		},
		"revision spec": func(_ *store.ProcurementRfqPublicationApproval, r *store.ProcurementRequestRevision) {
			r.Spec = nil
		},
		"revision city": func(_ *store.ProcurementRfqPublicationApproval, r *store.ProcurementRequestRevision) {
			r.Locality = ptr("x")
		},
		"revision date": func(_ *store.ProcurementRfqPublicationApproval, r *store.ProcurementRequestRevision) {
			r.DeliveryDate = ptr(day.AddDate(0, 0, 1))
		},
	} {
		a, r := approvalRow(), revisionRow()
		mutate(&a, &r)
		got, err := assemble(a, r, compiled{})
		if err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		if got.sellerHash == base.sellerHash {
			t.Errorf("改 %s，賣家可見內容的 hash 沒變", name)
		}
	}
}

func TestAssembledSellerHashIgnoresFieldsTheSellerNeverSees(t *testing.T) {
	base, _ := assemble(approvalRow(), revisionRow(), compiled{})
	a, r := approvalRow(), revisionRow()
	r.BudgetPerUnit = ptr(int64(1))
	a.ID, a.ExpiresAt = ids.New[ids.PublicationApprovalID](uuid.NewV7), day
	got, _ := assemble(a, r, compiled{})
	if got.sellerHash != base.sellerHash {
		t.Error("買家自己的預算、核准的 ID 與到期時間賣家看不到，不該進賣家可見內容的 hash")
	}
}

func sellerBase() model.SellerFacing {
	return model.SellerFacing{
		Item: "帆布袋", ItemLabel: "帆布袋", Quantity: ptr(int32(3)), Unit: ptr("PIECE"), Spec: "米白", DeliveryArea: model.DeliveryArea{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000020"},
		DeliveryDate: ptr(day), ResponseDate: day.AddDate(0, 0, -3), BuyerNote: "請盡快",
		Currency: "TWD", LowerBoundAmount: 100, UpperBoundAmount: 200,
	}
}

func TestSellerHashCoversEveryPayloadField(t *testing.T) {
	want, err := rfqhash.SellerFacing(sellerInput(rfqhash.SchemaV3, sellerBase()))
	if err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*model.SellerFacing){
		"item":        func(p *model.SellerFacing) { p.Item = "x" },
		"label":       func(p *model.SellerFacing) { p.ItemLabel = "x" },
		"quantity":    func(p *model.SellerFacing) { p.Quantity = nil },
		"unit":        func(p *model.SellerFacing) { p.Unit = ptr("SET") },
		"spec":        func(p *model.SellerFacing) { p.Spec = "" },
		"exact":       func(p *model.SellerFacing) { p.ExactMatchRequired = true },
		"region":      func(p *model.SellerFacing) { p.DeliveryArea.RegionCode = "x" },
		"area":        func(p *model.SellerFacing) { p.DeliveryArea.AdministrativeArea = "x" },
		"locality":    func(p *model.SellerFacing) { p.DeliveryArea.Locality = "x" },
		"date":        func(p *model.SellerFacing) { p.DeliveryDate = nil },
		"deadline":    func(p *model.SellerFacing) { p.ResponseDate = day },
		"note":        func(p *model.SellerFacing) { p.BuyerNote = "x" },
		"currency":    func(p *model.SellerFacing) { p.Currency = "USD" },
		"lower bound": func(p *model.SellerFacing) { p.LowerBoundAmount++ },
		"upper bound": func(p *model.SellerFacing) { p.UpperBoundAmount++ },
	} {
		p := sellerBase()
		mutate(&p)
		if got, _ := rfqhash.SellerFacing(sellerInput(rfqhash.SchemaV3, p)); got == want {
			t.Errorf("改 %s，賣家可見內容的 hash 沒變", name)
		}
	}
}

func TestAudienceHashCoversEveryApprovalField(t *testing.T) {
	base := store.ProcurementRfqPublicationApproval{SchemaVersion: rfqhash.SchemaV3}
	want, err := rfqhash.Audience(audienceInput(base, nil))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := rfqhash.Audience(audienceInput(base, []ids.StoreID{idfixture.Store(1)})); got == want {
		t.Error("多一家店，受眾的 hash 沒變")
	}
}

func TestAudienceShape(t *testing.T) {
	set, a, b := ids.New[ids.CandidateSetID](uuid.NewV7), ids.New[ids.CandidateID](uuid.NewV7), ids.New[ids.CandidateID](uuid.NewV7)
	zero := time.Time{}
	for _, tc := range []struct {
		name  string
		in    PreviewPublicationInput
		field string
	}{
		{"direct", PreviewPublicationInput{CandidateSetID: set, SelectedCandidateIDs: []ids.CandidateID{a, b}}, ""},
		{"direct without a set", PreviewPublicationInput{SelectedCandidateIDs: []ids.CandidateID{a}}, "CandidateSetID"},
		{"direct without candidates", PreviewPublicationInput{CandidateSetID: set}, "SelectedCandidateIDs"},
		{"direct with a duplicate", PreviewPublicationInput{CandidateSetID: set, SelectedCandidateIDs: []ids.CandidateID{a, b, a}}, "SelectedCandidateIDs[2]"},
		{"empty", PreviewPublicationInput{}, "CandidateSetID"},
		{"zero deadline", PreviewPublicationInput{ResponseDeadline: &zero}, "ResponseDeadline"},
	} {
		err := checkAudienceShape(uitext.ZhTW, tc.in)
		if tc.field == "" {
			if err != nil {
				t.Errorf("%s：不該有錯：%v", tc.name, err)
			}
			continue
		}
		var ae *apperr.Error
		if !errors.As(err, &ae) || ae.Kind() != apperr.KindInvalidInput || len(ae.FieldViolations()) != 1 || ae.FieldViolations()[0].Field != tc.field {
			t.Errorf("%s：要 INVALID_ARGUMENT 指向 %s，得到 %v", tc.name, tc.field, err)
		}
	}
}

func TestDeadlineOfDefaultsToThirtyDaysAfterTheTaipeiDayOfTheFirstCall(t *testing.T) {
	at := time.Date(2026, 11, 22, 16, 30, 0, 0, time.UTC)
	given := time.Date(2026, 12, 1, 5, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name string
		in   *time.Time
		want time.Time
	}{
		{"沒填", nil, time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)},
		{"有填只取曆日", &given, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)},
	} {
		if got := deadlineOf(tc.in, at); !got.Equal(tc.want) {
			t.Errorf("%s：%s，要 %s", tc.name, got, tc.want)
		}
	}
}
