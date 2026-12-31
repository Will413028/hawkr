package httpapi

import (
	"log/slog"
	"maps"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/Will413028/hawkr/backend/internal/httpapi/adminauth"
	"github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	cartv1alpha1 "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/cart/v1alpha1"
	catalogv1alpha1 "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1"
	commonv1alpha1 "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	procurementv1alpha1 "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	modcatalog "github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	modmoderation "github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	modsocial "github.com/Will413028/hawkr/backend/internal/modules/social"
)

func customerDescriptorsForTest(t *testing.T) []protoreflect.ServiceDescriptor {
	t.Helper()
	services, err := connectServices(Deps{Moderation: &modmoderation.Module{}, Social: &modsocial.Module{}, Catalog: &modcatalog.Module{}, ClosingOrders: struct{ httpseller.ClosingOrders }{}, Stats: characterize.Stats(t), WebOrigin: characterize.WebOrigin(t), Images: characterize.Images(t), Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	descriptors, err := customerServiceDescriptors(services)
	if err != nil {
		t.Fatal(err)
	}
	return descriptors
}

func TestEveryIdentifierFieldMustBeClassified(t *testing.T) {
	descriptors := customerDescriptorsForTest(t)
	const name = "/hawkr.ordering.v1alpha1.OrderingAppService/ShipOrder"
	for what, c := range map[string]struct {
		change func(fields)
		want   string
	}{
		"漏歸類":     {func(f fields) { delete(f, "order_no") }, "的識別欄位 order_no 沒有歸類"},
		"多歸類":     {func(f fields) { f["note"] = f["order_no"] }, "歸類了 note，但它不是請求的識別欄位"},
		"關係不合法":   {func(f fields) { f["order_no"] = field{0, refusalNotFound} }, "的欄位 order_no 的關係 0 不合法"},
		"拒絕樣子不合法": {func(f fields) { f["order_no"] = field{relationOwned, 0} }, "的欄位 order_no 的拒絕樣子 0 不合法"},
		"擁有卻不拒絕":  {func(f fields) { f["order_no"] = field{relationOwned, refusalNone} }, "的欄位 order_no 的關係和拒絕樣子矛盾"},
	} {
		table := maps.Clone(customerProcedures)
		p := table[name]
		p.fields = maps.Clone(p.fields)
		c.change(p.fields)
		table[name] = p
		if err := checkProcedureTable("t", table, sellerDeclarations(), descriptors); err == nil || !strings.Contains(err.Error(), name+" "+c.want) {
			t.Errorf("%s：%v", what, err)
		}
	}
}

func TestAReportTargetIsClassifiedForEverySubjectKind(t *testing.T) {
	const name = "/hawkr.moderation.v1alpha1.ModerationAppService/SubmitReport"
	message := customerProcedures[name].subjects["target.id"][commonv1alpha1.SubjectKind_SUBJECT_KIND_CHAT_MESSAGE]
	if message.relation != relationParticipant || message.refusal != refusalNotFound {
		t.Errorf("聊天訊息的歸類 = %+v", message)
	}
	table := maps.Clone(customerProcedures)
	p := table[name]
	bySubject := maps.Clone(p.subjects["target.id"])
	delete(bySubject, commonv1alpha1.SubjectKind_SUBJECT_KIND_CHAT_MESSAGE)
	p.subjects = map[string]subjects{"target.id": bySubject}
	table[name] = p
	err := checkProcedureTable("t", table, sellerDeclarations(), customerDescriptorsForTest(t))
	if err == nil || !strings.Contains(err.Error(), name+" 的欄位 target.id 沒有歸類 SUBJECT_KIND_CHAT_MESSAGE") {
		t.Errorf("%v", err)
	}
}

func TestOnlyPaginationAndUUIDIdempotencyKeysAreNotIdentifiers(t *testing.T) {
	for name, c := range map[string]struct {
		message protoreflect.ProtoMessage
		want    []string
	}{
		"採購的 request_id 是需求的 ID":  {&procurementv1alpha1.SubmitTurnRequest{}, []string{"request_id"}},
		"UUID4 的 request_id 是冪等鍵": {&catalogv1alpha1.AdjustStockRequest{}, []string{"sku_id"}},
		"分頁欄位":                    {&catalogv1alpha1.ListMyProductsRequest{}, nil},
		"巢狀與清單":                   {&cartv1alpha1.SetShippingSelectionRequest{}, []string{"option_handle", "selected_sku_ids", "store_id"}},
	} {
		if got := identifierPaths(c.message.ProtoReflect().Descriptor()); !slices.Equal(got, c.want) {
			t.Errorf("%s：%v，預期 %v", name, got, c.want)
		}
	}
}

func TestACapabilityRequiresAStoreIdentity(t *testing.T) {
	descriptors := customerDescriptorsForTest(t)
	for _, name := range []string{
		"/hawkr.coupon.v1alpha1.CouponAppService/CreateCampaign",
		"/hawkr.ordering.v1alpha1.OrderingAppService/ShipOrder",
		"/hawkr.delegation.v1alpha1.DelegationAppService/ListMyDelegationSessions",
		"/hawkr.seller.v1alpha1.SellerAppService/GetMyStore",
		"/hawkr.chat.v1alpha1.ChatAppService/SendMessage",
	} {
		table := maps.Clone(customerProcedures)
		p := table[name]
		p.identities &^= storeIdentities
		table[name] = p
		if err := checkProcedureTable("t", table, sellerDeclarations(), descriptors); err == nil || !strings.Contains(err.Error(), name+" 宣告了賣家能力，可用身分卻沒有店家") {
			t.Errorf("%s：%v", name, err)
		}
	}
}

func TestNoSideEffectsMethodsMustBeDeclaredAsReads(t *testing.T) {
	descriptors := customerDescriptorsForTest(t)
	table := maps.Clone(customerProcedures)
	p := table[procGetProfile]
	p.effect = EffectSelfService
	table[procGetProfile] = p
	if err := checkProcedureTable("t", table, sellerDeclarations(), descriptors); err == nil || !strings.Contains(err.Error(), procGetProfile+" 的 proto 標了 NO_SIDE_EFFECTS") {
		t.Errorf("%v", err)
	}
}

func TestEveryDeclarationSaysWhereTheCapabilityIsChecked(t *testing.T) {
	access := accessTable(customerProcedures, sellerDeclarations())
	for name, want := range map[string]rpc.SellerAccess{
		"/hawkr.coupon.v1alpha1.CouponAppService/CreateCampaign":        rpc.AtResolver(seller.CapMarketing),
		"/hawkr.catalog.v1alpha1.SellerCatalogAppService/CreateProduct": rpc.AtResolver(seller.CapProductManage),
		"/hawkr.imageai.v1alpha1.ImageAiAppService/TransformImage":      rpc.AtResolver(seller.CapProductManage),
		"/hawkr.ordering.v1alpha1.OrderingAppService/ShipOrder":         rpc.AtResolver(seller.CapOrderFulfill),
		"/hawkr.ordering.v1alpha1.OrderingAppService/CancelSellerOrder": rpc.AtResolver(seller.CapOrderContract),
		"/hawkr.chat.v1alpha1.ChatAppService/SendMessage":               rpc.InModule(seller.CapChatSend),
		"/hawkr.crm.v1alpha1.CrmAppService/ListTags":                    rpc.InModule(seller.CapMarketing),
		"/hawkr.seller.v1alpha1.SellerAppService/GetMyStore":            rpc.AtInterceptor(seller.CapAccountSelfRead),
	} {
		if got := access[name].Seller; got != want {
			t.Errorf("%s 的宣告 = %+v，預期 %+v", name, got, want)
		}
	}
	for _, name := range []string{
		"/hawkr.imageai.v1alpha1.ImageAiAppService/ListAiStyles",
		"/hawkr.ordering.v1alpha1.OrderingAppService/RevealRecipientContact",
		"/hawkr.social.v1alpha1.SocialPublicService/GetPost",
		"/hawkr.seller.v1alpha1.SellerPublicService/RecordProductView",
	} {
		if got := access[name].Seller; got.Capability != "" || got.Exemption == "" {
			t.Errorf("%s 的宣告 = %+v，預期豁免", name, got)
		}
	}
	if got := access["/hawkr.buyer.v1alpha1.BuyerAppService/GetAddress"].Identities; got != rpc.CallerBuyer {
		t.Errorf("GetAddress 的身分 = %d", got)
	}
}

func TestEveryStoreIdentityNeedsASellerDeclaration(t *testing.T) {
	descriptors := customerDescriptorsForTest(t)
	all := sellerDeclarations()
	stores := 0
	for name, p := range customerProcedures {
		if p.identities&storeIdentities == 0 {
			continue
		}
		stores++
		short := maps.Clone(all)
		delete(short, name)
		if err := checkProcedureTable("t", customerProcedures, short, descriptors); err == nil || !strings.Contains(err.Error(), name+" 的可用身分含店家，卻沒有賣家能力宣告或豁免") {
			t.Errorf("缺 %s 的賣家宣告卻通過了檢查：%v", name, err)
		}
	}
	if stores == 0 {
		t.Fatal("沒有任何含店家身分的方法")
	}
}

func TestEveryCustomerFileRouteIsDeclaredAndEveryDeclarationHasARoute(t *testing.T) {
	routes := fileRoutes(Deps{Ordering: &ordering.Module{}, Buyer: &buyer.Module{}, Seller: &seller.Module{}, Media: &media.Module{}, Logger: slog.New(slog.DiscardHandler)})
	var customer []string
	for _, route := range routes {
		if adminauth.IsAdminFileRoute(route.pattern) {
			continue
		}
		customer = append(customer, route.pattern)
		if err := checkFileRoute(route.pattern, route.customer); err != nil {
			t.Error(err)
		}
	}
	slices.Sort(customer)
	if want := slices.Sorted(maps.Keys(customerFileRoutes)); !slices.Equal(customer, want) {
		t.Fatalf("顧客檔案路由 = %q，宣告 = %q", customer, want)
	}
}

func TestAFileRouteCapabilityIsCheckedByTheResolver(t *testing.T) {
	const pattern = "GET /api/files/x/{asset}"
	declare := func(a rpc.SellerAccess) *fileDeclaration {
		return &fileDeclaration{identities: rpc.CallerStore, seller: a, fields: fields{"asset": {relationOwned, refusalNotFound}}}
	}
	for _, a := range []rpc.SellerAccess{rpc.InModule(seller.CapOrderFulfill), rpc.AtInterceptor(seller.CapOrderFulfill)} {
		if err := checkFileRoute(pattern, declare(a)); err == nil || !strings.Contains(err.Error(), "只能由解析器檢查") {
			t.Errorf("檢查位置 %d：%v", a.Site, err)
		}
	}
	for _, a := range []rpc.SellerAccess{rpc.AtResolver(seller.CapOrderFulfill), rpc.Exempt("x")} {
		if err := checkFileRoute(pattern, declare(a)); err != nil {
			t.Error(err)
		}
	}
}

func TestNotIdentifierNamesMustExistInARequest(t *testing.T) {
	descriptors := customerDescriptorsForTest(t)
	if stale := staleNotIdentifiers(descriptors); len(stale) != 0 {
		t.Fatal(stale)
	}
	if stale := staleNotIdentifiers(nil); len(stale) != len(notIdentifierNames) {
		t.Fatalf("清單裡不存在的項目要全部回報：%q", stale)
	}
}

func TestIdentifierSuffixesAreClassifiedOrListed(t *testing.T) {
	descriptors := customerDescriptorsForTest(t)
	const name = "/hawkr.seller.v1alpha1.SellerPublicService/GetStore"
	table := maps.Clone(customerProcedures)
	p := table[name]
	p.fields = nil
	table[name] = p
	if err := checkProcedureTable("t", table, sellerDeclarations(), descriptors); err == nil || !strings.Contains(err.Error(), name+" 的識別欄位 store_code 沒有歸類") {
		t.Fatalf("store_code 沒歸類卻通過了檢查：%v", err)
	}
}
