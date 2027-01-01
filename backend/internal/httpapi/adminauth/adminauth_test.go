package adminauth

import (
	"bytes"
	"context"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/bizcalendar/v1/bizcalendarv1connect"
	catalogv1connect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/catalog/v1/catalogv1connect"
	couponv1connect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/coupon/v1/couponv1connect"
	delegationv1connect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/delegation/v1/delegationv1connect"
	discoveryv1connect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/discovery/v1/discoveryv1connect"
	identityv1connect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/identity/v1/identityv1connect"
	imageaiv1connect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/imageai/v1/imageaiv1connect"
	moderationv1connect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1/moderationv1connect"
	notificationv1connect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/notification/v1/notificationv1connect"
	orderingv1connect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/ordering/v1/orderingv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/payment/v1/paymentv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1/sellerv1connect"
	socialv1connect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/social/v1/socialv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func principal(kind identity.PrincipalKind, n int64, roles ...adminperm.Role) identity.Principal {
	p := identity.Principal{Kind: kind, AdminRoles: roles}
	if kind == identity.PrincipalAdmin {
		p.AdminID = idfixture.Admin(n)
	} else {
		p.AccountID = idfixture.Account(n)
	}
	return p
}

func declaredServices(t *testing.T) []protoreflect.ServiceDescriptor {
	t.Helper()
	seen := map[string]bool{}
	var out []protoreflect.ServiceDescriptor
	for procedure := range declarations {
		name, _, _ := strings.Cut(strings.TrimPrefix(procedure, "/"), "/")
		if seen[name] {
			continue
		}
		seen[name] = true
		d, err := protoregistry.GlobalFiles.FindDescriptorByName(protoreflect.FullName(name))
		if err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		out = append(out, d.(protoreflect.ServiceDescriptor))
	}
	return out
}

func methodCount(t *testing.T) int {
	n := 0
	for _, svc := range declaredServices(t) {
		n += svc.Methods().Len()
	}
	return n
}

func TestDeclarationsMatchTheServiceDescriptors(t *testing.T) {
	svcs := declaredServices(t)
	if err := Check(svcs); err != nil {
		t.Fatal(err)
	}
	if got, want := len(declarations), methodCount(t); got != want || got != 161 {
		t.Fatalf("declarations=%d methods=%d，預期 161", got, want)
	}

	for procedure := range declarations {
		table := maps.Clone(declarations)
		delete(table, procedure)
		if err := checkDeclarations(table, svcs); err == nil || !strings.Contains(err.Error(), procedure+" 沒有授權宣告") {
			t.Errorf("移除 %s 的宣告：err=%v", procedure, err)
		}
	}

	stale := maps.Clone(declarations)
	stale["/hawkr.admin.identity.v1.IdentityAdminService/NoSuchMethod"] = requires(adminperm.IdentityAccountsList, auditReadOnly)
	if err := checkDeclarations(stale, svcs); err == nil || !strings.Contains(err.Error(), "NoSuchMethod 有宣告，但 service 沒有這個方法") {
		t.Errorf("多出不存在的方法：err=%v", err)
	}

	const procedure = "/hawkr.admin.identity.v1.IdentityAdminService/ListAccounts"
	for name, d := range map[string]declaration{
		"空宣告":        {},
		"權限又豁免":      {permission: adminperm.IdentityAccountsList, exemptReason: "理由", audit: auditReadOnly},
		"不在目錄的權限":    requires("identity.no_such.list", auditReadOnly),
		"沒有理由的豁免":    exempt("", auditReadOnly),
		"權限的值是空字串後綴": requires(" ", auditReadOnly),
		"沒有紀錄模式":     requires(adminperm.IdentityAccountsList, ""),
		"不認得的紀錄模式":   requires(adminperm.IdentityAccountsList, "later"),
	} {
		table := maps.Clone(declarations)
		table[procedure] = d
		if err := checkDeclarations(table, svcs); err == nil || !strings.Contains(err.Error(), procedure) {
			t.Errorf("%s：err=%v", name, err)
		}
	}
}

func TestOnlyGetSessionAndSignOutAreExempt(t *testing.T) {
	var exempted []string
	for procedure, d := range declarations {
		if d.exemptReason != "" {
			exempted = append(exempted, procedure)
		}
	}
	slices.Sort(exempted)
	want := []string{
		"/hawkr.admin.identity.v1.IdentityAdminService/GetSession",
		"/hawkr.admin.identity.v1.IdentityAdminService/SignOut",
	}
	if !slices.Equal(exempted, want) {
		t.Fatalf("豁免 = %v，預期 %v", exempted, want)
	}
}

func sharesCreatePermission(a, b string) bool {
	create := []string{
		delegationv1connect.DelegationAdminServiceStartDelegationProcedure,
		delegationv1connect.DelegationAdminServiceGetSessionProcedure,
		delegationv1connect.DelegationAdminServiceEndSessionProcedure,
	}
	measures := []string{
		moderationv1connect.ModerationAdminServiceCreateMeasureProcedure,
		moderationv1connect.ModerationAdminServiceGetTakedownImagesProcedure,
	}
	lifts := []string{
		moderationv1connect.ModerationAdminServiceRevokeMeasureProcedure,
		moderationv1connect.ModerationAdminServiceListSameImageSamplesProcedure,
		moderationv1connect.ModerationAdminServiceReactivateSamplesProcedure,
	}
	measureReads := []string{
		moderationv1connect.ModerationAdminServiceGetMeasureProcedure,
		moderationv1connect.ModerationAdminServiceGetSampleCorrectionStatsProcedure,
	}
	auditReads := []string{
		delegationv1connect.DelegationAdminServiceListAuditLogsProcedure,
		identityv1connect.IdentityAdminServiceListAdminsProcedure,
	}
	within := func(group []string) bool { return slices.Contains(group, a) && slices.Contains(group, b) }
	return within(create) || within(measures) || within(lifts) || within(measureReads) || within(auditReads)
}

func TestEachPermissionBelongsToOneMethod(t *testing.T) {
	seen := map[adminperm.Permission]string{}
	for procedure, d := range declarations {
		if d.permission == "" {
			continue
		}
		if other, dup := seen[d.permission]; dup && !sharesCreatePermission(procedure, other) {
			t.Errorf("%s 與 %s 共用 %s", procedure, other, d.permission)
		}
		seen[d.permission] = procedure
	}
}

func TestInterceptorDecisions(t *testing.T) {
	var logs bytes.Buffer
	i := &interceptor{table: declarations, log: slog.New(slog.NewTextHandler(&logs, nil))}
	owner := principal(identity.PrincipalAdmin, 3, adminperm.RoleOwner)
	zero := principal(identity.PrincipalAdmin, 4)

	for procedure, d := range declarations {
		ctx := rpc.WithPrincipal(context.Background(), zero)
		err := i.enter(ctx, procedure)
		switch {
		case d.exemptReason != "" && err != nil:
			t.Errorf("零角色的管理員呼叫豁免的 %s = %v", procedure, err)
		case d.exemptReason == "" && apperr.KindOf(err) != apperr.KindPermissionDenied:
			t.Errorf("零角色的管理員呼叫 %s = %v，預期 permission denied", procedure, err)
		}
		if err := i.enter(rpc.WithPrincipal(context.Background(), owner), procedure); err != nil {
			t.Errorf("OWNER 呼叫 %s = %v", procedure, err)
		}
	}

	const undeclared = "/hawkr.admin.identity.v1.IdentityAdminService/NoSuchMethod"
	logs.Reset()
	if err := i.enter(rpc.WithPrincipal(context.Background(), owner), undeclared); apperr.KindOf(err) != apperr.KindPermissionDenied {
		t.Fatalf("沒有宣告的 procedure = %v", err)
	}
	if !strings.Contains(logs.String(), "admin_id="+idfixture.Admin(3).String()) || !strings.Contains(logs.String(), undeclared) {
		t.Errorf("拒絕沒有記下管理員與 procedure：%s", logs.String())
	}

	for _, procedure := range []string{
		"/hawkr.content.v1.ContentPublicService/ListLiveBanners",
		"/hawkr.seller.v1.SellerAppService/GetMyStore",
	} {
		if err := i.enter(context.Background(), procedure); err != nil {
			t.Errorf("非 admin 的 %s = %v", procedure, err)
		}
	}

	for name, ctx := range map[string]context.Context{
		"帳號":    rpc.WithPrincipal(context.Background(), principal(identity.PrincipalAccount, 7)),
		"沒有呼叫者": context.Background(),
	} {
		if err := i.enter(ctx, "/hawkr.admin.identity.v1.IdentityAdminService/GetSession"); apperr.KindOf(err) != apperr.KindPermissionDenied {
			t.Errorf("%s = %v", name, err)
		}
	}
}

func TestAccountWithAdminRolesIsStillNotAdmin(t *testing.T) {
	p := principal(identity.PrincipalAccount, 7, adminperm.RoleOwner)
	if p.AdminAllows(adminperm.IdentityAccountsList) {
		t.Fatal("帳號不得因 AdminRoles 而被允許")
	}
}

func TestInterceptorGuardsAConnectHandler(t *testing.T) {
	const declared = "/hawkr.admin.identity.v1.IdentityAdminService/ListAccounts"
	const undeclared = "/hawkr.admin.identity.v1.IdentityAdminService/NoSuchMethod"
	guard := NewInterceptor(slog.New(slog.DiscardHandler))
	var called int
	var current identity.Principal
	mux := http.NewServeMux()
	for _, procedure := range []string{declared, undeclared} {
		mux.Handle(procedure, connect.NewUnaryHandler(procedure,
			func(context.Context, *connect.Request[emptypb.Empty]) (*connect.Response[emptypb.Empty], error) {
				called++
				return connect.NewResponse(&emptypb.Empty{}), nil
			}, connect.WithInterceptors(rpc.NewInterceptor(slog.New(slog.DiscardHandler)), guard)))
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r.WithContext(rpc.WithPrincipal(r.Context(), current)))
	}))
	t.Cleanup(srv.Close)
	call := func(procedure string) error {
		_, err := connect.NewClient[emptypb.Empty, emptypb.Empty](srv.Client(), srv.URL+procedure, connect.WithProtoJSON()).
			CallUnary(t.Context(), connect.NewRequest(&emptypb.Empty{}))
		return err
	}

	current = principal(identity.PrincipalAdmin, 3, adminperm.RoleOwner)
	if err := call(declared); err != nil || called != 1 {
		t.Fatalf("OWNER 呼叫宣告的方法 = %v，handler %d 次", err, called)
	}
	for name, p := range map[string]identity.Principal{"零角色": principal(identity.PrincipalAdmin, 4), "OWNER 但沒有宣告": principal(identity.PrincipalAdmin, 3, adminperm.RoleOwner)} {
		current, called = p, 0
		procedure := declared
		if strings.HasPrefix(name, "OWNER") {
			procedure = undeclared
		}
		if err := call(procedure); connect.CodeOf(err) != connect.CodePermissionDenied || called != 0 {
			t.Errorf("%s：err=%v，handler %d 次", name, err, called)
		}
	}
}

func TestEveryProspectMethodDeclaresItsOwnPermission(t *testing.T) {
	want := map[string]adminperm.Permission{
		sellerv1connect.SellerProspectAdminServiceListProspectsProcedure:            adminperm.SellerProspectsList,
		sellerv1connect.SellerProspectAdminServiceCreateProspectProcedure:           adminperm.SellerProspectsCreate,
		sellerv1connect.SellerProspectAdminServicePreviewProspectProcedure:          adminperm.SellerProspectsPreview,
		sellerv1connect.SellerProspectAdminServiceGetProspectProcedure:              adminperm.SellerProspectsGet,
		sellerv1connect.SellerProspectAdminServiceUpdateProspectProcedure:           adminperm.SellerProspectsUpdate,
		sellerv1connect.SellerProspectAdminServiceArchiveProspectProcedure:          adminperm.SellerProspectsArchive,
		sellerv1connect.SellerProspectAdminServiceRestoreProspectProcedure:          adminperm.SellerProspectsRestore,
		sellerv1connect.SellerProspectAdminServiceMergeProspectsProcedure:           adminperm.SellerProspectsMerge,
		sellerv1connect.SellerProspectAdminServiceConvertProspectProcedure:          adminperm.SellerProspectsConvert,
		sellerv1connect.SellerProspectAdminServiceListProspectDuplicatesProcedure:   adminperm.SellerProspectDuplicatesList,
		sellerv1connect.SellerProspectAdminServiceListProspectTaxIDMatchesProcedure: adminperm.SellerProspectTaxIDMatchesList,
		sellerv1connect.SellerProspectAdminServiceMarkProspectsDistinctProcedure:    adminperm.SellerProspectDistinctPairsCreate,
	}
	svc := sellerv1connect.SellerProspectAdminServiceName
	d, err := protoregistry.GlobalFiles.FindDescriptorByName(protoreflect.FullName(svc))
	if err != nil {
		t.Fatal(err)
	}
	if n := d.(protoreflect.ServiceDescriptor).Methods().Len(); n != len(want) {
		t.Fatalf("service 有 %d 支方法，測試列了 %d 支", n, len(want))
	}
	seen := map[adminperm.Permission]bool{}
	for procedure, permission := range want {
		got, ok := declarations[procedure]
		if !ok || got.permission != permission || got.exemptReason != "" {
			t.Errorf("%s 的宣告 = %+v，預期 %s", procedure, got, permission)
		}
		if seen[permission] {
			t.Errorf("權限 %s 被兩支方法共用", permission)
		}
		seen[permission] = true
		if !adminperm.Allows([]adminperm.Role{adminperm.RoleOwner}, permission) || adminperm.Allows(nil, permission) {
			t.Errorf("%s：OWNER 要允許、零角色要拒絕", permission)
		}
	}
}

func TestMarkLinkedAccountReviewedRequiresItsOwnPermission(t *testing.T) {
	const procedure = moderationv1connect.ModerationAdminServiceMarkLinkedAccountReviewedProcedure
	got, ok := declarations[procedure]
	if !ok || got.permission != "moderation.measures.review_linked_account" || got.exemptReason != "" {
		t.Fatalf("宣告 = %+v", got)
	}
	i := &interceptor{table: declarations, log: slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))}
	zero := principal(identity.PrincipalAdmin, 4)
	if err := i.enter(rpc.WithPrincipal(context.Background(), zero), procedure); apperr.KindOf(err) != apperr.KindPermissionDenied {
		t.Errorf("零角色的管理員 = %v，預期 permission denied", err)
	}
	if err := i.enter(rpc.WithPrincipal(context.Background(), principal(identity.PrincipalAdmin, 3, adminperm.RoleOwner)), procedure); err != nil {
		t.Errorf("OWNER = %v", err)
	}
}

func TestPaymentPurgeActionsRequireTheirOwnPermissions(t *testing.T) {
	for procedure, want := range map[string]adminperm.Permission{
		paymentv1connect.PaymentAdminServiceRetryPaymentAccountPurgeProcedure:           "payment.accounts.retry_purge",
		paymentv1connect.PaymentAdminServiceDeletePaymentAccountMappingProcedure:        "payment.accounts.delete_mapping",
		paymentv1connect.PaymentAdminServiceRetryPaymentRefundProcedure:                 "payment.refunds.retry",
		paymentv1connect.PaymentAdminServiceRecordExternalPaymentRefundProcedure:        "payment.refunds.record_external",
		paymentv1connect.PaymentAdminServiceRecordExternalSettlementPayoutProcedure:     "payment.settlements.record_external",
		paymentv1connect.PaymentAdminServiceRecordPaymentRefundDisputeRecoveryProcedure: "payment.refunds.record_recovery",
		paymentv1connect.PaymentAdminServiceListPaymentRefundDuplicatesProcedure:        "payment.refund_duplicates.list",
		paymentv1connect.PaymentAdminServiceResolvePaymentRefundDuplicateProcedure:      "payment.refund_duplicates.resolve",
		paymentv1connect.PaymentAdminServiceListPaymentDisputesProcedure:                "payment.disputes.list",
		paymentv1connect.PaymentAdminServiceAssignPaymentDisputeProcedure:               "payment.disputes.assign",
		paymentv1connect.PaymentAdminServiceSetPaymentDisputeAbsorbedProcedure:          "payment.disputes.set_absorbed",
	} {
		got, ok := declarations[procedure]
		if !ok || got.permission != want || got.exemptReason != "" || !adminperm.InCatalog(want) {
			t.Fatalf("%s 的宣告 = %+v", procedure, got)
		}
		i := &interceptor{table: declarations, log: slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))}
		if err := i.enter(rpc.WithPrincipal(context.Background(), principal(identity.PrincipalAdmin, 4)), procedure); apperr.KindOf(err) != apperr.KindPermissionDenied {
			t.Errorf("%s：沒有角色的管理員 = %v，預期 permission denied", procedure, err)
		}
		if err := i.enter(rpc.WithPrincipal(context.Background(), principal(identity.PrincipalAdmin, 3, adminperm.RoleOwner)), procedure); err != nil {
			t.Errorf("%s：OWNER = %v", procedure, err)
		}
	}
	if declarations[paymentv1connect.PaymentAdminServiceRetryPaymentAccountPurgeProcedure].permission == declarations[paymentv1connect.PaymentAdminServiceDeletePaymentAccountMappingProcedure].permission {
		t.Error("重試關閉與刪除對應共用同一個權限")
	}
}

func TestMatchReviewActionsRequireTheirOwnPermissions(t *testing.T) {
	for procedure, want := range map[string]adminperm.Permission{
		moderationv1connect.ModerationAdminServiceGetMatchReviewProcedure:     adminperm.ModerationMatchReviewsGet,
		moderationv1connect.ModerationAdminServiceResolveMatchReviewProcedure: adminperm.ModerationMatchReviewsResolve,
	} {
		got, ok := declarations[procedure]
		if !ok || got.permission != want || got.exemptReason != "" || !adminperm.InCatalog(want) {
			t.Fatalf("%s 的宣告 = %+v，預期 %s", procedure, got, want)
		}
		if want == adminperm.ModerationMatchReviewsGet && got.audit != auditReadOnly {
			t.Errorf("%s 的紀錄模式 = %s，預期 readOnly", procedure, got.audit)
		}
		if want == adminperm.ModerationMatchReviewsResolve && got.audit != auditAudited {
			t.Errorf("%s 的紀錄模式 = %s，預期 audited", procedure, got.audit)
		}
	}
}

func TestEveryDeclarationHasAnAuditModeAndPaymentWritesAreAudited(t *testing.T) {
	svcs := declaredServices(t)
	for procedure := range declarations {
		table := maps.Clone(declarations)
		d := table[procedure]
		d.audit = ""
		table[procedure] = d
		if err := checkDeclarations(table, svcs); err == nil || !strings.Contains(err.Error(), procedure) {
			t.Errorf("%s 沒有紀錄模式卻通過檢查：err=%v", procedure, err)
		}
	}
	wantAudited := []string{
		bizcalendarv1connect.BizCalendarAdminServiceImportHolidayCalendarProcedure,
		catalogv1connect.CatalogAdminServiceCreateCollectionProcedure,
		catalogv1connect.CatalogAdminServiceUpdateCollectionProcedure,
		catalogv1connect.CatalogAdminServiceDeleteCollectionProcedure,
		discoveryv1connect.DiscoveryAdminServiceReplaceHomeLayoutProcedure,
		couponv1connect.CouponAdminServiceCreateCampaignProcedure,
		couponv1connect.CouponAdminServicePublishCampaignProcedure,
		couponv1connect.CouponAdminServiceEndCampaignProcedure,
		couponv1connect.CouponAdminServiceGrantVouchersProcedure,
		couponv1connect.CouponAdminServiceVoidVoucherProcedure,
		couponv1connect.CouponAdminServiceSetSellerQuotaProcedure,
		imageaiv1connect.ImageAiAdminServiceCreateAiStyleProcedure,
		imageaiv1connect.ImageAiAdminServiceUpdateAiStyleProcedure,
		imageaiv1connect.ImageAiAdminServiceSetDefaultAiStyleProcedure,
		imageaiv1connect.ImageAiAdminServiceDeleteAiStyleProcedure,
		imageaiv1connect.ImageAiAdminServiceUpdateAiQuotaProcedure,
		imageaiv1connect.ImageAiAdminServiceDeleteAiQuotaProcedure,
		delegationv1connect.DelegationAdminServiceStartDelegationProcedure,
		delegationv1connect.DelegationAdminServiceRevokeSessionProcedure,
		delegationv1connect.DelegationAdminServiceEndSessionProcedure,
		delegationv1connect.DelegationAdminServiceGrantAuthorizationProcedure,
		delegationv1connect.DelegationAdminServiceUpdateAuthorizationProcedure,
		delegationv1connect.DelegationAdminServiceRevokeAuthorizationProcedure,
		moderationv1connect.ModerationAdminServiceDecideCaseProcedure,
		moderationv1connect.ModerationAdminServiceCreateMeasureProcedure,
		moderationv1connect.ModerationAdminServiceMarkReportProcedure,
		moderationv1connect.ModerationAdminServiceChangeCaseSeverityProcedure,
		moderationv1connect.ModerationAdminServiceCreateCaseNoteProcedure,
		moderationv1connect.ModerationAdminServiceCreateCaseInquiryProcedure,
		moderationv1connect.ModerationAdminServiceRecordCaseInquiryReplyProcedure,
		moderationv1connect.ModerationAdminServiceWithdrawCaseInquiryProcedure,
		moderationv1connect.ModerationAdminServiceUpdateMeasureProcedure,
		moderationv1connect.ModerationAdminServiceEndMeasureProcedure,
		moderationv1connect.ModerationAdminServiceRevokeMeasureProcedure,
		moderationv1connect.ModerationAdminServiceScheduleMeasureReviewProcedure,
		moderationv1connect.ModerationAdminServiceMarkLinkedAccountReviewedProcedure,
		moderationv1connect.ModerationAdminServiceDecideAppealProcedure,
		moderationv1connect.ModerationAdminServiceDecideRemediationProcedure,
		notificationv1connect.NotificationAdminServiceCreateAnnouncementProcedure,
		notificationv1connect.NotificationAdminServiceResendDeliveriesProcedure,
		orderingv1connect.OrderingAdminServiceRevealRecipientContactProcedure,
		orderingv1connect.OrderingAdminServiceRevealReturnDetailsProcedure,
		paymentv1connect.PaymentAdminServiceDeletePaymentAccountMappingProcedure,
		paymentv1connect.PaymentAdminServiceRetryPaymentAccountCreateProcedure,
		paymentv1connect.PaymentAdminServiceRetryPaymentAccountPurgeProcedure,
		paymentv1connect.PaymentAdminServiceRetryOrderSettlementProcedure,
		paymentv1connect.PaymentAdminServiceRecordExternalSettlementPayoutProcedure,
		paymentv1connect.PaymentAdminServiceResolvePaymentAnomalyProcedure,
		paymentv1connect.PaymentAdminServiceRetryPaymentRefundProcedure,
		paymentv1connect.PaymentAdminServiceRecordExternalPaymentRefundProcedure,
		paymentv1connect.PaymentAdminServiceRecordPaymentRefundDisputeRecoveryProcedure,
		paymentv1connect.PaymentAdminServiceResolvePaymentRefundDuplicateProcedure,
		paymentv1connect.PaymentAdminServiceAssignPaymentDisputeProcedure,
		paymentv1connect.PaymentAdminServiceSetPaymentDisputeAbsorbedProcedure,
		orderingv1connect.OrderingAdminServiceWaiveOrderRefundProcedure,
		moderationv1connect.ModerationAdminServiceResolveMatchReviewProcedure,
		moderationv1connect.ModerationAdminServiceReactivateSamplesProcedure,
		moderationv1connect.ModerationAdminServiceCreateAuthorityOrderProcedure,
		moderationv1connect.ModerationAdminServiceCompleteAuthorityOrderProcedure,
		moderationv1connect.ModerationAdminServiceExtendAuthorityOrderHoldProcedure,
		moderationv1connect.ModerationAdminServiceRecordAuthorityTargetNoticeProcedure,
		moderationv1connect.ModerationAdminServiceRevokeAuthorityOrderProcedure,
		moderationv1connect.ModerationAdminServiceCreateMeasureNoteProcedure,
		identityv1connect.IdentityAdminServiceRevealAccountEmailProcedure,
		sellerv1connect.SellerAdminServiceRevealStoreContactProcedure,
	}
	slices.Sort(wantAudited)
	if got := AuditedProcedures(); !slices.Equal(got, wantAudited) {
		t.Fatalf("audited = %v，預期 %v", got, wantAudited)
	}
	for _, p := range []string{paymentv1connect.PaymentAdminServiceGetPaymentAccountProcedure, paymentv1connect.PaymentAdminServiceRefreshPaymentAccountProcedure} {
		if declarations[p].audit != auditReadOnly {
			t.Errorf("%s 應該是 readOnly（只讀取或重讀 provider 刷新快取，不改領域決定）", p)
		}
	}
	if pending := AuditPendingProcedures(); slices.ContainsFunc(pending, func(p string) bool { return strings.Contains(p, ".payment.") }) {
		t.Errorf("payment 的後台方法不得是 auditPending：%v", pending)
	}
}

func TestOnlyReadsAndNamedExceptionsAreReadOnly(t *testing.T) {
	exceptions := map[string]string{
		"RefreshPaymentAccount": "同步重讀 provider 並覆寫快取，結果由 provider 決定，不是管理員的決定",
		"PreflightDelegation":   "read-only eligibility check before a delegation starts, changes no domain state",
		"SignOut":               "結束管理員自己的 session，不是領域狀態",
		"SearchOrders":          "filtered order list, changes no state",
	}
	for procedure, d := range declarations {
		if d.audit != auditReadOnly {
			continue
		}
		method := procedure[strings.LastIndex(procedure, "/")+1:]
		if strings.HasPrefix(method, "Get") || strings.HasPrefix(method, "List") || strings.HasPrefix(method, "BatchGet") || method == "PreviewProspect" || method == "PreviewHolidayCalendar" {
			continue
		}
		if _, ok := exceptions[method]; !ok {
			t.Errorf("%s 標成 readOnly 但不是讀取，也不在例外清單", procedure)
		}
	}
}

var frozenAuditPending = []string{
	"/hawkr.admin.content.v1.ContentAdminService/CreateAppVersionGate",
	"/hawkr.admin.content.v1.ContentAdminService/CreateBanner",
	"/hawkr.admin.content.v1.ContentAdminService/DeleteBanner",
	"/hawkr.admin.content.v1.ContentAdminService/UpdateAppVersionGate",
	"/hawkr.admin.content.v1.ContentAdminService/UpdateBanner",
	"/hawkr.admin.identity.v1.IdentityAdminService/DeleteAccount",
	"/hawkr.admin.seller.v1.SellerAdminService/ApproveKYC",
	"/hawkr.admin.seller.v1.SellerAdminService/RejectKYC",
	"/hawkr.admin.seller.v1.SellerAdminService/RequeryKYCRegistration",
	"/hawkr.admin.seller.v1.SellerProspectAdminService/ArchiveProspect",
	"/hawkr.admin.seller.v1.SellerProspectAdminService/ConvertProspect",
	"/hawkr.admin.seller.v1.SellerProspectAdminService/CreateProspect",
	"/hawkr.admin.seller.v1.SellerProspectAdminService/MarkProspectsDistinct",
	"/hawkr.admin.seller.v1.SellerProspectAdminService/MergeProspects",
	"/hawkr.admin.seller.v1.SellerProspectAdminService/RestoreProspect",
	"/hawkr.admin.seller.v1.SellerProspectAdminService/UpdateProspect",
}

func TestAuditPendingIsFrozenAndOnlyShrinks(t *testing.T) {
	allowed := map[string]bool{}
	for _, p := range frozenAuditPending {
		if allowed[p] {
			t.Errorf("凍結清單重複列出 %s", p)
		}
		allowed[p] = true
	}
	for _, p := range AuditPendingProcedures() {
		if !allowed[p] {
			t.Errorf("%s 宣告了 auditPending，但它不在凍結清單內：新的後台寫入方法必須宣告 auditAudited 並呼叫 adminaudit.Record", p)
		}
	}
	for p := range allowed {
		d, ok := declarations[p]
		if !ok {
			t.Errorf("凍結清單列出的 %s 沒有宣告：方法刪除後也要從清單刪掉", p)
			continue
		}
		if d.audit != auditPending {
			t.Errorf("%s 已經不是 auditPending（%s）：從凍結清單刪掉它，清單只能縮小", p, d.audit)
		}
	}
}

func TestModerationAdminMethodsDeclareTheirOwnPermission(t *testing.T) {
	for procedure, want := range map[string]struct {
		perm  adminperm.Permission
		audit auditMode
	}{
		moderationv1connect.ModerationAdminServiceListCasesProcedure:                 {adminperm.ModerationCasesList, auditReadOnly},
		moderationv1connect.ModerationAdminServiceGetCaseProcedure:                   {adminperm.ModerationCasesGet, auditReadOnly},
		moderationv1connect.ModerationAdminServiceListCaseReportsProcedure:           {adminperm.ModerationCaseReportsList, auditReadOnly},
		moderationv1connect.ModerationAdminServiceListReportsProcedure:               {adminperm.ModerationReportsList, auditReadOnly},
		moderationv1connect.ModerationAdminServiceListEnforcedBuyersProcedure:        {adminperm.ModerationEnforcedBuyersList, auditReadOnly},
		moderationv1connect.ModerationAdminServiceDecideCaseProcedure:                {adminperm.ModerationCasesDecide, auditAudited},
		moderationv1connect.ModerationAdminServiceCreateMeasureProcedure:             {adminperm.ModerationMeasuresCreate, auditAudited},
		moderationv1connect.ModerationAdminServiceGetTakedownImagesProcedure:         {adminperm.ModerationMeasuresCreate, auditReadOnly},
		moderationv1connect.ModerationAdminServiceUpdateMeasureProcedure:             {adminperm.ModerationMeasuresUpdate, auditAudited},
		moderationv1connect.ModerationAdminServiceEndMeasureProcedure:                {adminperm.ModerationMeasuresEnd, auditAudited},
		moderationv1connect.ModerationAdminServiceRevokeMeasureProcedure:             {adminperm.ModerationMeasuresRevoke, auditAudited},
		moderationv1connect.ModerationAdminServiceScheduleMeasureReviewProcedure:     {adminperm.ModerationMeasuresScheduleReview, auditAudited},
		moderationv1connect.ModerationAdminServiceMarkLinkedAccountReviewedProcedure: {adminperm.ModerationMeasuresReviewLinkedAccount, auditAudited},
		moderationv1connect.ModerationAdminServiceDecideAppealProcedure:              {adminperm.ModerationMeasuresDecideAppeal, auditAudited},
		moderationv1connect.ModerationAdminServiceDecideRemediationProcedure:         {adminperm.ModerationMeasuresDecideRemediation, auditAudited},
	} {
		d, ok := declarations[procedure]
		if !ok || d.permission != want.perm || d.exemptReason != "" || d.audit != want.audit {
			t.Errorf("%s 的宣告 = %+v，預期權限 %s、紀錄模式 %s", procedure, d, want.perm, want.audit)
		}
	}
}

func TestNotificationAdminMethodsDeclareTheirOwnPermission(t *testing.T) {
	for procedure, want := range map[string]struct {
		perm  adminperm.Permission
		audit auditMode
	}{
		notificationv1connect.NotificationAdminServiceCreateAnnouncementProcedure:         {adminperm.NotificationAnnouncementsCreate, auditAudited},
		notificationv1connect.NotificationAdminServiceListAnnouncementsProcedure:          {adminperm.NotificationAnnouncementsList, auditReadOnly},
		notificationv1connect.NotificationAdminServiceResendDeliveriesProcedure:           {adminperm.NotificationDeliveriesResend, auditAudited},
		notificationv1connect.NotificationAdminServiceListUnreachedNotificationsProcedure: {adminperm.NotificationUnreachedNotificationsList, auditReadOnly},
	} {
		d, ok := declarations[procedure]
		if !ok || d.permission != want.perm || d.exemptReason != "" || d.audit != want.audit {
			t.Errorf("%s 的宣告 = %+v，預期權限 %s、紀錄模式 %s", procedure, d, want.perm, want.audit)
		}
	}
}

func TestCouponAdminMethodsDeclareTheirOwnPermission(t *testing.T) {
	for procedure, want := range map[string]struct {
		perm  adminperm.Permission
		audit auditMode
	}{
		couponv1connect.CouponAdminServiceCreateCampaignProcedure:    {adminperm.CouponCampaignsCreate, auditAudited},
		couponv1connect.CouponAdminServicePublishCampaignProcedure:   {adminperm.CouponCampaignsPublish, auditAudited},
		couponv1connect.CouponAdminServiceEndCampaignProcedure:       {adminperm.CouponCampaignsEnd, auditAudited},
		couponv1connect.CouponAdminServiceGrantVouchersProcedure:     {adminperm.CouponVouchersGrant, auditAudited},
		couponv1connect.CouponAdminServiceVoidVoucherProcedure:       {adminperm.CouponVouchersVoid, auditAudited},
		couponv1connect.CouponAdminServiceSetSellerQuotaProcedure:    {adminperm.CouponSellerQuotasUpdate, auditAudited},
		couponv1connect.CouponAdminServiceGetSellerQuotaProcedure:    {adminperm.CouponSellerQuotasGet, auditReadOnly},
		couponv1connect.CouponAdminServiceListCampaignsProcedure:     {adminperm.CouponCampaignsList, auditReadOnly},
		couponv1connect.CouponAdminServiceGetCampaignProcedure:       {adminperm.CouponCampaignsGet, auditReadOnly},
		couponv1connect.CouponAdminServiceListBuyerVouchersProcedure: {adminperm.CouponVouchersList, auditReadOnly},
	} {
		d, ok := declarations[procedure]
		if !ok || d.permission != want.perm || d.exemptReason != "" || d.audit != want.audit {
			t.Errorf("%s 的宣告 = %+v，預期權限 %s、紀錄模式 %s", procedure, d, want.perm, want.audit)
		}
	}
	if pending := AuditPendingProcedures(); slices.ContainsFunc(pending, func(p string) bool { return strings.Contains(p, ".coupon.") }) {
		t.Errorf("coupon 的後台方法不得是 auditPending：%v", pending)
	}
	n := 0
	for _, p := range AuditedProcedures() {
		if strings.Contains(p, ".coupon.") {
			n++
		}
	}
	if n != 6 {
		t.Errorf("coupon 的 audited 方法 = %d，預期 6", n)
	}
}

func TestSocialAdminMethodsDeclareTheirOwnPermission(t *testing.T) {
	d, ok := declarations[socialv1connect.SocialAdminServiceListPostsProcedure]
	if !ok || d.permission != adminperm.SocialPostsList || d.exemptReason != "" || d.audit != auditReadOnly {
		t.Errorf("ListPosts 的宣告 = %+v，預期權限 %s、紀錄模式 %s", d, adminperm.SocialPostsList, auditReadOnly)
	}
}

func TestOrderingAdminMethodsDeclareTheirOwnPermissionAndRefuseZeroRoles(t *testing.T) {
	want := map[string]adminperm.Permission{
		orderingv1connect.OrderingAdminServiceSearchOrdersProcedure:           adminperm.OrderingOrdersList,
		orderingv1connect.OrderingAdminServiceGetOrderProcedure:               adminperm.OrderingOrdersGet,
		orderingv1connect.OrderingAdminServiceRevealRecipientContactProcedure: adminperm.OrderingRecipientContactsReveal,
		orderingv1connect.OrderingAdminServiceRevealReturnDetailsProcedure:    adminperm.OrderingReturnDetailsReveal,
		orderingv1connect.OrderingAdminServiceWaiveOrderRefundProcedure:       adminperm.OrderingRefundsWaive,
	}
	i := &interceptor{table: declarations, log: slog.New(slog.DiscardHandler)}
	zero := rpc.WithPrincipal(context.Background(), principal(identity.PrincipalAdmin, 4))
	for procedure, permission := range want {
		if d := declarations[procedure]; d.permission != permission || d.exemptReason != "" {
			t.Errorf("%s declaration = %+v, want %s", procedure, d, permission)
		}
		if err := i.enter(zero, procedure); apperr.KindOf(err) != apperr.KindPermissionDenied {
			t.Errorf("zero-role admin calling %s = %v, want permission denied", procedure, err)
		}
	}
}

func TestContactRevealMethodsDeclareTheirOwnPermissionAndRefuseZeroRoles(t *testing.T) {
	want := map[string]adminperm.Permission{
		identityv1connect.IdentityAdminServiceRevealAccountEmailProcedure:  adminperm.IdentityAccountEmailsReveal,
		orderingv1connect.OrderingAdminServiceRevealReturnDetailsProcedure: adminperm.OrderingReturnDetailsReveal,
		sellerv1connect.SellerAdminServiceRevealStoreContactProcedure:      adminperm.SellerStoreContactsReveal,
	}
	i := &interceptor{table: declarations, log: slog.New(slog.DiscardHandler)}
	zero := rpc.WithPrincipal(context.Background(), principal(identity.PrincipalAdmin, 4))
	for procedure, permission := range want {
		if d := declarations[procedure]; d.permission != permission || d.audit != auditAudited || d.exemptReason != "" {
			t.Errorf("%s declaration = %+v, want %s audited", procedure, d, permission)
		}
		if err := i.enter(zero, procedure); apperr.KindOf(err) != apperr.KindPermissionDenied {
			t.Errorf("zero-role admin calling %s = %v, want permission denied", procedure, err)
		}
	}
}

func TestListAdminsRequiresTheAuditLogReadPermission(t *testing.T) {
	procedure := identityv1connect.IdentityAdminServiceListAdminsProcedure
	d := declarations[procedure]
	if d.permission != adminperm.DelegationAuditLogsList || d.audit != auditReadOnly || d.exemptReason != "" {
		t.Fatalf("%s declaration = %+v, want %s read only", procedure, d, adminperm.DelegationAuditLogsList)
	}
	i := &interceptor{table: declarations, log: slog.New(slog.DiscardHandler)}
	for name, p := range map[string]identity.Principal{
		"zero-role admin": principal(identity.PrincipalAdmin, 4),
		"customer":        principal(identity.PrincipalAccount, 4),
	} {
		if err := i.enter(rpc.WithPrincipal(context.Background(), p), procedure); apperr.KindOf(err) != apperr.KindPermissionDenied {
			t.Errorf("%s calling %s = %v, want permission denied", name, procedure, err)
		}
	}
	if err := i.enter(rpc.WithPrincipal(context.Background(), principal(identity.PrincipalAdmin, 4, adminperm.RoleOwner)), procedure); err != nil {
		t.Errorf("owner calling %s = %v", procedure, err)
	}
}

func TestReferenceLookupsRequireTheirOwnPermission(t *testing.T) {
	i := &interceptor{table: declarations, log: slog.New(slog.DiscardHandler)}
	for procedure, permission := range map[string]adminperm.Permission{
		identityv1connect.IdentityAdminServiceBatchGetAdminsProcedure:            adminperm.IdentityAdminsBatchGet,
		identityv1connect.IdentityAdminServiceBatchGetAccountReferencesProcedure: adminperm.IdentityAccountReferencesBatchGet,
	} {
		d := declarations[procedure]
		if d.permission != permission || d.audit != auditReadOnly || d.exemptReason != "" {
			t.Errorf("%s declaration = %+v, want %s read only", procedure, d, permission)
		}
		for name, p := range map[string]identity.Principal{
			"zero-role admin": principal(identity.PrincipalAdmin, 4),
			"customer":        principal(identity.PrincipalAccount, 4),
		} {
			if err := i.enter(rpc.WithPrincipal(context.Background(), p), procedure); apperr.KindOf(err) != apperr.KindPermissionDenied {
				t.Errorf("%s calling %s = %v, want permission denied", name, procedure, err)
			}
		}
		if err := i.enter(rpc.WithPrincipal(context.Background(), principal(identity.PrincipalAdmin, 4, adminperm.RoleOwner)), procedure); err != nil {
			t.Errorf("owner calling %s = %v", procedure, err)
		}
	}
}

func TestDelegationAdminMethodsDeclareTheirOwnPermissionAndRefuseZeroRoles(t *testing.T) {
	want := map[string]adminperm.Permission{
		delegationv1connect.DelegationAdminServicePreflightDelegationProcedure:      adminperm.DelegationSessionsPreflight,
		delegationv1connect.DelegationAdminServiceStartDelegationProcedure:          adminperm.DelegationSessionsCreate,
		delegationv1connect.DelegationAdminServiceListSessionsProcedure:             adminperm.DelegationSessionsList,
		delegationv1connect.DelegationAdminServiceRevokeSessionProcedure:            adminperm.DelegationSessionsRevoke,
		delegationv1connect.DelegationAdminServiceGetSessionProcedure:               adminperm.DelegationSessionsCreate,
		delegationv1connect.DelegationAdminServiceEndSessionProcedure:               adminperm.DelegationSessionsCreate,
		delegationv1connect.DelegationAdminServiceGetSessionSummaryProcedure:        adminperm.DelegationSessionsGet,
		delegationv1connect.DelegationAdminServiceListAuditLogsProcedure:            adminperm.DelegationAuditLogsList,
		delegationv1connect.DelegationAdminServiceListCapabilitiesProcedure:         adminperm.DelegationCapabilitiesList,
		delegationv1connect.DelegationAdminServiceListAuthorizationsProcedure:       adminperm.DelegationAuthorizationsList,
		delegationv1connect.DelegationAdminServiceGetAuthorizationProcedure:         adminperm.DelegationAuthorizationsGet,
		delegationv1connect.DelegationAdminServiceGrantAuthorizationProcedure:       adminperm.DelegationAuthorizationsCreate,
		delegationv1connect.DelegationAdminServiceUpdateAuthorizationProcedure:      adminperm.DelegationAuthorizationsUpdate,
		delegationv1connect.DelegationAdminServiceRevokeAuthorizationProcedure:      adminperm.DelegationAuthorizationsRevoke,
		delegationv1connect.DelegationAdminServiceListAuthorizationHistoryProcedure: adminperm.DelegationAuthorizationHistoryList,
	}
	i := &interceptor{table: declarations, log: slog.New(slog.DiscardHandler)}
	zero := rpc.WithPrincipal(context.Background(), principal(identity.PrincipalAdmin, 4))
	for procedure, permission := range want {
		if d := declarations[procedure]; d.permission != permission || d.exemptReason != "" {
			t.Errorf("%s declaration = %+v, want %s", procedure, d, permission)
		}
		if err := i.enter(zero, procedure); apperr.KindOf(err) != apperr.KindPermissionDenied {
			t.Errorf("zero-role admin calling %s = %v, want permission denied", procedure, err)
		}
	}
}
