package httpapi

import (
	"context"
	"fmt"
	"slices"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
)

type buyerRestrictionRule int

const (
	restrictedBuyerBlocked buyerRestrictionRule = iota + 1

	restrictedBuyerAllowed

	restrictedBuyerCheckedByModule
)

func (r buyerRestrictionRule) valid() bool {
	return r == restrictedBuyerBlocked || r == restrictedBuyerAllowed || r == restrictedBuyerCheckedByModule
}

var buyerRestrictionRules = map[string]buyerRestrictionRule{
	"/hawkr.buyer.v1alpha1.BuyerAppService/UpdateProfile":                              restrictedBuyerAllowed,
	"/hawkr.buyer.v1alpha1.BuyerAppService/CreateAddress":                              restrictedBuyerAllowed,
	"/hawkr.buyer.v1alpha1.BuyerAppService/UpdateAddress":                              restrictedBuyerAllowed,
	"/hawkr.buyer.v1alpha1.BuyerAppService/DeleteAddress":                              restrictedBuyerAllowed,
	"/hawkr.buyer.v1alpha1.BuyerAppService/AddFavorite":                                restrictedBuyerAllowed,
	"/hawkr.buyer.v1alpha1.BuyerAppService/RemoveFavorite":                             restrictedBuyerAllowed,
	"/hawkr.buyer.v1alpha1.BuyerAppService/FollowStore":                                restrictedBuyerCheckedByModule,
	"/hawkr.buyer.v1alpha1.BuyerAppService/UnfollowStore":                              restrictedBuyerAllowed,
	"/hawkr.buyer.v1alpha1.BuyerAppService/RecordVisit":                                restrictedBuyerAllowed,
	"/hawkr.buyer.v1alpha1.BuyerAppService/ClearVisits":                                restrictedBuyerAllowed,
	"/hawkr.buyer.v1alpha1.BuyerAppService/SubscribeRestock":                           restrictedBuyerAllowed,
	"/hawkr.buyer.v1alpha1.BuyerAppService/UnsubscribeRestock":                         restrictedBuyerAllowed,
	"/hawkr.payment.v1alpha1.PaymentAppService/CreatePayment":                          restrictedBuyerAllowed,
	"/hawkr.assistant.v1alpha1.AssistantAppService/SendAssistantMessage":               restrictedBuyerAllowed,
	"/hawkr.imageai.v1alpha1.ImageAiAppService/TransformImage":                         restrictedBuyerAllowed,
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/SubmitTurn":                restrictedBuyerAllowed,
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/CancelRun":                 restrictedBuyerAllowed,
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/ResumeRun":                 restrictedBuyerAllowed,
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/StartCandidateSearch":      restrictedBuyerAllowed,
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/ToggleSelection":           restrictedBuyerAllowed,
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/SubmitAnswer":              restrictedBuyerAllowed,
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/Rewind":                    restrictedBuyerAllowed,
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/PreviewRfqPublication":     restrictedBuyerAllowed,
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/ExecuteRfqPublication":     restrictedBuyerCheckedByModule,
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/RenameConversation":        restrictedBuyerAllowed,
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/DeleteConversation":        restrictedBuyerAllowed,
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/PutShortlistEntry":         restrictedBuyerAllowed,
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/DeleteShortlistEntry":      restrictedBuyerAllowed,
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/AcceptSellerQuote":         restrictedBuyerCheckedByModule,
	"/hawkr.procurement.v1alpha1.SellerProcurementAppService/SubmitSellerResponse":     restrictedBuyerAllowed,
	"/hawkr.procurement.v1alpha1.SellerProcurementAppService/WithdrawSellerResponse":   restrictedBuyerAllowed,
	"/hawkr.procurement.v1alpha1.SellerProcurementAppService/DeclineRfqPublication":    restrictedBuyerAllowed,
	"/hawkr.identity.v1alpha1.IdentityAppService/SetContactEmail":                      restrictedBuyerAllowed,
	"/hawkr.moderation.v1alpha1.ModerationAppService/SubmitReport":                     restrictedBuyerAllowed,
	"/hawkr.media.v1alpha1.MediaAppService/BeginUpload":                                restrictedBuyerAllowed,
	"/hawkr.media.v1alpha1.MediaAppService/CompleteUpload":                             restrictedBuyerAllowed,
	"/hawkr.media.v1alpha1.MediaAppService/BeginSecureUpload":                          restrictedBuyerAllowed,
	"/hawkr.social.v1alpha1.SocialAppService/SharePost":                                restrictedBuyerCheckedByModule,
	"/hawkr.social.v1alpha1.SocialAppService/LikePost":                                 restrictedBuyerCheckedByModule,
	"/hawkr.social.v1alpha1.SocialAppService/UnlikePost":                               restrictedBuyerAllowed,
	"/hawkr.social.v1alpha1.SocialAppService/LikeComment":                              restrictedBuyerCheckedByModule,
	"/hawkr.social.v1alpha1.SocialAppService/UnlikeComment":                            restrictedBuyerAllowed,
	"/hawkr.social.v1alpha1.SocialAppService/CreateComment":                            restrictedBuyerCheckedByModule,
	"/hawkr.social.v1alpha1.SocialAppService/UpdateComment":                            restrictedBuyerCheckedByModule,
	"/hawkr.social.v1alpha1.SocialAppService/DeleteComment":                            restrictedBuyerAllowed,
	"/hawkr.social.v1alpha1.SocialAppService/CreateForumEntry":                         restrictedBuyerCheckedByModule,
	"/hawkr.social.v1alpha1.SocialAppService/UpdateForumEntry":                         restrictedBuyerCheckedByModule,
	"/hawkr.social.v1alpha1.SocialAppService/DeleteForumEntry":                         restrictedBuyerAllowed,
	"/hawkr.social.v1alpha1.SocialAppService/CreatePost":                               restrictedBuyerAllowed,
	"/hawkr.social.v1alpha1.SocialAppService/UpdatePost":                               restrictedBuyerAllowed,
	"/hawkr.social.v1alpha1.SocialAppService/PublishPost":                              restrictedBuyerAllowed,
	"/hawkr.social.v1alpha1.SocialAppService/UnpublishPost":                            restrictedBuyerAllowed,
	"/hawkr.social.v1alpha1.SocialAppService/DeletePost":                               restrictedBuyerAllowed,
	"/hawkr.social.v1alpha1.SocialAppService/SchedulePost":                             restrictedBuyerAllowed,
	"/hawkr.social.v1alpha1.SocialAppService/CancelPostSchedule":                       restrictedBuyerAllowed,
	"/hawkr.review.v1alpha1.ReviewAppService/ReplyReview":                              restrictedBuyerAllowed,
	"/hawkr.review.v1alpha1.ReviewAppService/CreateReview":                             restrictedBuyerBlocked,
	"/hawkr.cart.v1alpha1.CartAppService/AddCartItem":                                  restrictedBuyerBlocked,
	"/hawkr.cart.v1alpha1.CartAppService/UpdateCartItemQuantity":                       restrictedBuyerBlocked,
	"/hawkr.cart.v1alpha1.CartAppService/RemoveCartItems":                              restrictedBuyerAllowed,
	"/hawkr.cart.v1alpha1.CartAppService/SetShippingSelection":                         restrictedBuyerBlocked,
	"/hawkr.ordering.v1alpha1.OrderingAppService/ConfirmCheckout":                      restrictedBuyerCheckedByModule,
	"/hawkr.ordering.v1alpha1.OrderingAppService/ShipOrder":                            restrictedBuyerAllowed,
	"/hawkr.ordering.v1alpha1.OrderingAppService/ConfirmReceipt":                       restrictedBuyerAllowed,
	"/hawkr.ordering.v1alpha1.OrderingAppService/CancelOrder":                          restrictedBuyerAllowed,
	"/hawkr.ordering.v1alpha1.OrderingAppService/CancelSellerOrder":                    restrictedBuyerAllowed,
	"/hawkr.ordering.v1alpha1.OrderingAppService/CreateReturnRequest":                  restrictedBuyerAllowed,
	"/hawkr.ordering.v1alpha1.OrderingAppService/ReportNotReceived":                    restrictedBuyerAllowed,
	"/hawkr.ordering.v1alpha1.OrderingAppService/WithdrawAfterSale":                    restrictedBuyerAllowed,
	"/hawkr.ordering.v1alpha1.OrderingAppService/ShipReturn":                           restrictedBuyerAllowed,
	"/hawkr.ordering.v1alpha1.OrderingAppService/ApproveReturnRequest":                 restrictedBuyerAllowed,
	"/hawkr.ordering.v1alpha1.OrderingAppService/RejectReturnRequest":                  restrictedBuyerAllowed,
	"/hawkr.ordering.v1alpha1.OrderingAppService/RefundReturnWithoutShipping":          restrictedBuyerAllowed,
	"/hawkr.ordering.v1alpha1.OrderingAppService/ConfirmReturnReceipt":                 restrictedBuyerAllowed,
	"/hawkr.ordering.v1alpha1.OrderingAppService/ExtendReturnConfirmation":             restrictedBuyerAllowed,
	"/hawkr.ordering.v1alpha1.OrderingAppService/ApproveNotReceivedReport":             restrictedBuyerAllowed,
	"/hawkr.ordering.v1alpha1.OrderingAppService/RejectNotReceivedReport":              restrictedBuyerAllowed,
	"/hawkr.ordering.v1alpha1.OrderingAppService/RefundSellerOrder":                    restrictedBuyerAllowed,
	"/hawkr.coupon.v1alpha1.CouponAppService/ClaimCoupon":                              restrictedBuyerCheckedByModule,
	"/hawkr.coupon.v1alpha1.CouponAppService/CreateCampaign":                           restrictedBuyerAllowed,
	"/hawkr.coupon.v1alpha1.CouponAppService/EndCampaign":                              restrictedBuyerAllowed,
	"/hawkr.crm.v1alpha1.CrmAppService/UpdateCustomer":                                 restrictedBuyerAllowed,
	"/hawkr.crm.v1alpha1.CrmAppService/CreateTag":                                      restrictedBuyerAllowed,
	"/hawkr.crm.v1alpha1.CrmAppService/UpdateTag":                                      restrictedBuyerAllowed,
	"/hawkr.crm.v1alpha1.CrmAppService/DeleteTag":                                      restrictedBuyerAllowed,
	"/hawkr.crm.v1alpha1.CrmAppService/AddCustomerTags":                                restrictedBuyerAllowed,
	"/hawkr.crm.v1alpha1.CrmAppService/RemoveCustomerTag":                              restrictedBuyerAllowed,
	"/hawkr.chat.v1alpha1.ChatAppService/SendMessage":                                  restrictedBuyerCheckedByModule,
	"/hawkr.chat.v1alpha1.ChatAppService/SendMessageToStore":                           restrictedBuyerCheckedByModule,
	"/hawkr.chat.v1alpha1.ChatAppService/SendMessageToBuyer":                           restrictedBuyerAllowed,
	"/hawkr.chat.v1alpha1.ChatAppService/MarkConversationRead":                         restrictedBuyerAllowed,
	"/hawkr.chat.v1alpha1.ChatAppService/MarkAllRead":                                  restrictedBuyerAllowed,
	"/hawkr.chat.v1alpha1.ChatAppService/MarkAllStoreRead":                             restrictedBuyerAllowed,
	"/hawkr.notification.v1alpha1.NotificationAppService/BatchDeleteInboxItems":        restrictedBuyerAllowed,
	"/hawkr.notification.v1alpha1.NotificationAppService/UpdateNotificationPreference": restrictedBuyerAllowed,
	"/hawkr.notification.v1alpha1.NotificationAppService/RegisterDeviceToken":          restrictedBuyerAllowed,
	"/hawkr.catalog.v1alpha1.SellerCatalogAppService/CreateProduct":                    restrictedBuyerAllowed,
	"/hawkr.catalog.v1alpha1.SellerCatalogAppService/UpdateProduct":                    restrictedBuyerAllowed,
	"/hawkr.catalog.v1alpha1.SellerCatalogAppService/SetProductStatus":                 restrictedBuyerAllowed,
	"/hawkr.catalog.v1alpha1.SellerCatalogAppService/DeleteProduct":                    restrictedBuyerAllowed,
	"/hawkr.catalog.v1alpha1.SellerCatalogAppService/AdjustStock":                      restrictedBuyerAllowed,
	"/hawkr.catalog.v1alpha1.SellerCatalogAppService/SetStock":                         restrictedBuyerAllowed,
	"/hawkr.catalog.v1alpha1.SellerCatalogAppService/BatchArchiveProducts":             restrictedBuyerAllowed,
	"/hawkr.seller.v1alpha1.SellerReportAppService/CreateReport":                       restrictedBuyerAllowed,
	"/hawkr.seller.v1alpha1.SellerReportAppService/AddReportSupplement":                restrictedBuyerAllowed,
	"/hawkr.seller.v1alpha1.SellerAppService/ApplyStore":                               restrictedBuyerCheckedByModule,
	"/hawkr.seller.v1alpha1.SellerAppService/CreateMyShippingProfile":                  restrictedBuyerAllowed,
	"/hawkr.seller.v1alpha1.SellerAppService/UpdateMyShippingProfile":                  restrictedBuyerAllowed,
	"/hawkr.seller.v1alpha1.SellerAppService/DeleteMyShippingProfile":                  restrictedBuyerAllowed,
	"/hawkr.seller.v1alpha1.SellerAppService/CreateMyShippingOption":                   restrictedBuyerAllowed,
	"/hawkr.seller.v1alpha1.SellerAppService/UpdateMyShippingOption":                   restrictedBuyerAllowed,
	"/hawkr.seller.v1alpha1.SellerAppService/DeleteMyShippingOption":                   restrictedBuyerAllowed,
	"/hawkr.seller.v1alpha1.SellerAppService/RefreshMyPaymentAccount":                  restrictedBuyerAllowed,
	"/hawkr.seller.v1alpha1.SellerAppService/UpdateMyStore":                            restrictedBuyerAllowed,
	"/hawkr.seller.v1alpha1.SellerAppService/CompleteMyStoreOnboarding":                restrictedBuyerAllowed,
	"/hawkr.seller.v1alpha1.SellerAppService/CloseMyStore":                             restrictedBuyerAllowed,
	"/hawkr.seller.v1alpha1.SellerAppService/CancelMyStoreClosing":                     restrictedBuyerAllowed,
	"/hawkr.seller.v1alpha1.SellerAppService/SaveKYCDraft":                             restrictedBuyerAllowed,
	"/hawkr.seller.v1alpha1.SellerAppService/SubmitKYC":                                restrictedBuyerAllowed,
	"/hawkr.seller.v1alpha1.SellerAppService/CancelKYC":                                restrictedBuyerAllowed,
	"/hawkr.seller.v1alpha1.SellerAppService/CreatePaymentOnboardingSession":           restrictedBuyerAllowed,
	"/hawkr.seller.v1alpha1.SellerAppService/SubmitAppeal":                             restrictedBuyerAllowed,
	"/hawkr.seller.v1alpha1.SellerAppService/RequestRemediation":                       restrictedBuyerAllowed,
	"/hawkr.seller.v1alpha1.SellerAppService/ReplyToInquiry":                           restrictedBuyerAllowed,
}

type buyerRestrictions interface {
	RequireAccountUnrestricted(ctx context.Context, accountID int64) error
}

type buyerRestrictionInterceptor struct {
	buyers buyerRestrictions
}

func (i buyerRestrictionInterceptor) check(ctx context.Context, procedure string) error {
	if buyerRestrictionRules[procedure] != restrictedBuyerBlocked {
		return nil
	}
	p, ok := rpc.PrincipalFrom(ctx)
	if !ok || p.Kind != identity.PrincipalAccount {
		return nil
	}
	return i.buyers.RequireAccountUnrestricted(ctx, p.ID)
}

func (i buyerRestrictionInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		if err := i.check(ctx, req.Spec().Procedure); err != nil {
			return nil, err
		}
		return next(ctx, req)
	}
}

func (i buyerRestrictionInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (i buyerRestrictionInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		if err := i.check(ctx, conn.Spec().Procedure); err != nil {
			return err
		}
		return next(ctx, conn)
	}
}

func checkBuyerRestrictionRules(services []service) error {
	descriptors, err := customerServiceDescriptors(services)
	if err != nil {
		return err
	}
	return checkBuyerRestrictionTable("httpapi/buyer_restrictions", buyerRestrictionRules, customerEffects, descriptors)
}

func checkBuyerRestrictionTable(scope string, table map[string]buyerRestrictionRule, effects map[string]Effect, descriptors []protoreflect.ServiceDescriptor) error {
	var missing []string
	for _, svc := range descriptors {
		methods := svc.Methods()
		for i := range methods.Len() {
			procedure := "/" + string(svc.FullName()) + "/" + string(methods.Get(i).Name())
			audience, _ := rpc.AudienceOf(procedure)
			needed := audience == rpc.AudienceApp && effects[procedure] == EffectWrite
			rule, declared := table[procedure]
			switch {
			case needed && !declared:
				missing = append(missing, procedure+" 沒有買家限制宣告")
			case !needed && declared:
				missing = append(missing, procedure+" 不是 App 的寫入，不該有買家限制宣告")
			case declared && !rule.valid():
				missing = append(missing, fmt.Sprintf("%s 的買家限制宣告 %d 不合法", procedure, int(rule)))
			}
		}
	}
	for procedure := range table {
		if !mounted(descriptors, procedure) {
			missing = append(missing, procedure+" 有買家限制宣告，但 service 沒有這個方法")
		}
	}
	if len(missing) == 0 {
		return nil
	}
	slices.Sort(missing)
	return fmt.Errorf("%s：%v", scope, missing)
}

func mounted(descriptors []protoreflect.ServiceDescriptor, procedure string) bool {
	for _, svc := range descriptors {
		methods := svc.Methods()
		for i := range methods.Len() {
			if procedure == "/"+string(svc.FullName())+"/"+string(methods.Get(i).Name()) {
				return true
			}
		}
	}
	return false
}
