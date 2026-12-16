package seller

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1/sellerv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

type fakeShippingFeeModule struct {
	Module
	settings     *model.ShippingFeeSettings
	saved        model.SaveShippingFeeInput
	saves        int
	err          error
	readID       int64
	configured   bool
	configuredID int64
}

func (f *fakeShippingFeeModule) ShippingFee(_ context.Context, storeID int64) (*model.ShippingFeeSettings, error) {
	f.readID = storeID
	if f.err != nil {
		return nil, f.err
	}
	if f.settings == nil {
		return nil, apperr.NotFound("shipping fee settings not found")
	}
	return f.settings, nil
}

func (f *fakeShippingFeeModule) ShippingFeeConfigured(_ context.Context, storeID int64) (bool, error) {
	f.configuredID = storeID
	return f.configured, f.err
}

func (f *fakeShippingFeeModule) SaveShippingFee(_ context.Context, in model.SaveShippingFeeInput) (model.ShippingFeeSettings, error) {
	f.saved = in
	f.saves++
	if f.err != nil {
		return model.ShippingFeeSettings{}, f.err
	}
	at := time.Date(2026, 11, 24, 1, 0, 0, 0, time.UTC)
	return model.ShippingFeeSettings{StoreID: in.StoreID, Rule: in.Rule, Version: in.ExpectedVersion + 1, CreatedAt: at, UpdatedAt: at}, nil
}

func shippingFeeApp(t *testing.T, m Module) *App {
	t.Helper()
	return mustApp(t, m, nil, rpc.Images{}, Dashboard{}, testStats(fakeFollowerCounts{}, fakeRatings{}))
}

func TestShippingFeeMethodsDeclareTheirCapabilities(t *testing.T) {
	if got := declarations[sellerv1alpha1connect.SellerAppServiceSaveMyShippingFeeProcedure]; got.capability != model.CapStorefrontWrite || got.exemptReason != "" {
		t.Errorf("SaveMyShippingFee 的宣告 = %+v", got)
	}
	if got := declarations[sellerv1alpha1connect.SellerAppServiceGetMyShippingFeeProcedure]; got.capability != model.CapAccountSelfRead || got.exemptReason != "" {
		t.Errorf("GetMyShippingFee 的宣告 = %+v", got)
	}
}

func TestGetMyShippingFeeReturnsNotFoundWhenUnconfigured(t *testing.T) {
	m := &fakeShippingFeeModule{}
	h := shippingFeeApp(t, m)
	got, err := h.GetMyShippingFee(ctxWithStore(currentStore()), connect.NewRequest(&pb.GetMyShippingFeeRequest{}))
	if got != nil || apperr.KindOf(err) != apperr.KindNotFound || m.readID != 11 {
		t.Fatalf("not configured: %+v err=%v readID=%d", got, err, m.readID)
	}
	at := time.Date(2026, 11, 24, 1, 0, 0, 0, time.UTC)
	m.settings = &model.ShippingFeeSettings{StoreID: 11, Rule: model.ShippingFeeRule{FlatFee: 0, HandlingDays: 3}, Version: 4, CreatedAt: at, UpdatedAt: at}
	got, err = h.GetMyShippingFee(ctxWithStore(currentStore()), connect.NewRequest(&pb.GetMyShippingFeeRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	s := got.Msg.GetSettings()
	if s == nil || s.FlatFee == nil || *s.FlatFee != 0 || s.FreeShippingThreshold != nil || s.GetHandlingDays() != 3 || s.GetEtag() != "4" {
		t.Fatalf("configured: %+v", s)
	}
	m.settings.Rule.FreeShippingThreshold = ptr(int64(500))
	got, _ = h.GetMyShippingFee(ctxWithStore(currentStore()), connect.NewRequest(&pb.GetMyShippingFeeRequest{}))
	if th := got.Msg.GetSettings().FreeShippingThreshold; th == nil || *th != 500 {
		t.Fatalf("threshold: %v", th)
	}
}

func TestSaveMyShippingFeeSendsTheActingStoreAndTheFormFields(t *testing.T) {
	m := &fakeShippingFeeModule{}
	h := shippingFeeApp(t, m)
	req := connect.NewRequest(&pb.SaveMyShippingFeeRequest{Settings: &pb.ShippingFeeSettings{FlatFee: ptr(int64(0)), HandlingDays: 2}})
	resp, err := h.SaveMyShippingFee(ctxWithStore(currentStore()), req)
	if err != nil {
		t.Fatal(err)
	}
	if m.saved.StoreID != 11 || m.saved.ExpectedVersion != 0 || m.saved.Rule.FlatFee != 0 || m.saved.Rule.FreeShippingThreshold != nil || m.saved.Rule.HandlingDays != 2 {
		t.Fatalf("created: %+v", m.saved)
	}
	if resp.Msg.GetSettings().GetEtag() != "1" {
		t.Fatalf("response: %+v", resp.Msg)
	}

	req = connect.NewRequest(&pb.SaveMyShippingFeeRequest{Settings: &pb.ShippingFeeSettings{
		FlatFee: ptr(int64(60)), FreeShippingThreshold: ptr(int64(500)), HandlingDays: 3, Etag: "5",
	}})
	if _, err := h.SaveMyShippingFee(ctxWithStore(currentStore()), req); err != nil {
		t.Fatal(err)
	}
	rule := m.saved.Rule
	if m.saved.StoreID != 11 || m.saved.ExpectedVersion != 5 || rule.FlatFee != 60 || rule.FreeShippingThreshold == nil || *rule.FreeShippingThreshold != 500 || rule.HandlingDays != 3 {
		t.Fatalf("updated: %+v", m.saved)
	}
}

func TestSaveMyShippingFeeRejectsMissingFieldsBeforeTheModule(t *testing.T) {
	m := &fakeShippingFeeModule{}
	h := shippingFeeApp(t, m)
	for name, c := range map[string]struct {
		settings *pb.ShippingFeeSettings
		kind     apperr.Kind
	}{
		"沒有 settings": {nil, apperr.KindInvalidInput},
		"沒有 flat_fee": {&pb.ShippingFeeSettings{HandlingDays: 3}, apperr.KindInvalidInput},
		"壞的 etag":     {&pb.ShippingFeeSettings{FlatFee: ptr(int64(1)), HandlingDays: 3, Etag: "x"}, apperr.KindVersionConflict},
	} {
		_, err := h.SaveMyShippingFee(ctxWithStore(currentStore()), connect.NewRequest(&pb.SaveMyShippingFeeRequest{Settings: c.settings}))
		if apperr.KindOf(err) != c.kind {
			t.Errorf("%s：err=%v", name, err)
		}
	}
	if m.saves != 0 {
		t.Fatalf("不合法的請求送到了模組：%d", m.saves)
	}
}

func TestShippingFeePathsPointAtRequestFields(t *testing.T) {
	if missing := rpc.CheckFieldPaths((&pb.SaveMyShippingFeeRequest{}).ProtoReflect().Descriptor(), shippingFeePaths); len(missing) > 0 {
		t.Fatalf("不存在的路徑 %v", missing)
	}
}

func TestShippingFeeHandlersWithoutAnActingStoreFailClosed(t *testing.T) {
	m := &fakeShippingFeeModule{}
	h := shippingFeeApp(t, m)
	if _, err := h.GetMyShippingFee(context.Background(), connect.NewRequest(&pb.GetMyShippingFeeRequest{})); apperr.KindOf(err) != apperr.KindInternal {
		t.Fatalf("get: %v", err)
	}
	req := connect.NewRequest(&pb.SaveMyShippingFeeRequest{Settings: &pb.ShippingFeeSettings{FlatFee: ptr(int64(1)), HandlingDays: 3}})
	if _, err := h.SaveMyShippingFee(context.Background(), req); apperr.KindOf(err) != apperr.KindInternal || m.saves != 0 {
		t.Fatalf("save: %v saves=%d", err, m.saves)
	}
}
