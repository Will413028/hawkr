package notification

import (
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
)

var testAccess = withDeclaredCapabilities(map[string]rpc.Access{
	"/hawkr.notification.v1alpha1.NotificationAppService/BatchDeleteInboxItems":        {Identities: rpc.CallerAccount},
	"/hawkr.notification.v1alpha1.NotificationAppService/DeleteDeviceToken":            {Identities: rpc.CallerAccount},
	"/hawkr.notification.v1alpha1.NotificationAppService/GetNotificationPreferences":   {Identities: rpc.CallerAccount | rpc.CallerStore},
	"/hawkr.notification.v1alpha1.NotificationAppService/GetUnreadCount":               {Identities: rpc.CallerAccount | rpc.CallerStore},
	"/hawkr.notification.v1alpha1.NotificationAppService/ListInboxItems":               {Identities: rpc.CallerAccount | rpc.CallerStore},
	"/hawkr.notification.v1alpha1.NotificationAppService/MarkAllInboxItemsRead":        {Identities: rpc.CallerAccount | rpc.CallerStore},
	"/hawkr.notification.v1alpha1.NotificationAppService/MarkInboxItemRead":            {Identities: rpc.CallerAccount},
	"/hawkr.notification.v1alpha1.NotificationAppService/RegisterDeviceToken":          {Identities: rpc.CallerAccount},
	"/hawkr.notification.v1alpha1.NotificationAppService/UpdateNotificationPreference": {Identities: rpc.CallerAccount | rpc.CallerStore},
	"/hawkr.notification.v1alpha1.NotificationAppService/WatchNotifications":           {Identities: rpc.CallerAccount | rpc.CallerStore},
})

func withDeclaredCapabilities(table map[string]rpc.Access) map[string]rpc.Access {
	for procedure, capability := range Capabilities() {
		access := table[procedure]
		access.EntryCapability = capability
		table[procedure] = access
	}
	return table
}
