package notification

import (
	"google.golang.org/protobuf/reflect/protoreflect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/notification/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/notification/v1alpha1/notificationv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

const accountScopedReason = "請求不帶受眾，只以登入的帳號為範圍（通知的擁有者是帳號），不以店家身分動作，沒有賣家能力可宣告"

var declarations = map[string]rpc.SellerAccess{
	notificationv1alpha1connect.NotificationAppServiceListInboxItemsProcedure:               rpc.AtResolver(seller.CapNotification),
	notificationv1alpha1connect.NotificationAppServiceGetUnreadCountProcedure:               rpc.AtResolver(seller.CapNotification),
	notificationv1alpha1connect.NotificationAppServiceMarkAllInboxItemsReadProcedure:        rpc.AtResolver(seller.CapNotification),
	notificationv1alpha1connect.NotificationAppServiceGetNotificationPreferencesProcedure:   rpc.AtResolver(seller.CapNotification),
	notificationv1alpha1connect.NotificationAppServiceUpdateNotificationPreferenceProcedure: rpc.AtResolver(seller.CapNotification),
	notificationv1alpha1connect.NotificationAppServiceWatchNotificationsProcedure:           rpc.AtResolver(seller.CapNotification),

	notificationv1alpha1connect.NotificationAppServiceMarkInboxItemReadProcedure:     rpc.Exempt(accountScopedReason),
	notificationv1alpha1connect.NotificationAppServiceBatchDeleteInboxItemsProcedure: rpc.Exempt(accountScopedReason),
	notificationv1alpha1connect.NotificationAppServiceRegisterDeviceTokenProcedure:   rpc.Exempt(accountScopedReason),
	notificationv1alpha1connect.NotificationAppServiceDeleteDeviceTokenProcedure:     rpc.Exempt(accountScopedReason),
}

func SellerDeclarations() map[string]rpc.SellerAccess {
	return rpc.SellerAccessTable(declarations)
}

func serviceDescriptor() protoreflect.ServiceDescriptor {
	return pb.File_hawkr_notification_v1alpha1_notification_proto.Services().ByName("NotificationAppService")
}
