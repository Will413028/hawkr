package chat

import (
	"context"
	"strings"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
)

var testAccess = map[string]rpc.Access{
	"/hawkr.chat.v1alpha1.ChatAppService/GetPresence":                 {Identities: rpc.CallerBuyer},
	"/hawkr.chat.v1alpha1.ChatAppService/GetStoreConversationByBuyer": {Identities: rpc.CallerStore},
	"/hawkr.chat.v1alpha1.ChatAppService/GetStorePresence":            {Identities: rpc.CallerStore},
	"/hawkr.chat.v1alpha1.ChatAppService/GetStoreUnreadCount":         {Identities: rpc.CallerStore},
	"/hawkr.chat.v1alpha1.ChatAppService/GetUnreadCount":              {Identities: rpc.CallerBuyer},
	"/hawkr.chat.v1alpha1.ChatAppService/ListConversations":           {Identities: rpc.CallerBuyer},
	"/hawkr.chat.v1alpha1.ChatAppService/ListMessages":                {Identities: rpc.CallerAccount | rpc.CallerBuyer | rpc.CallerStoreOptional},
	"/hawkr.chat.v1alpha1.ChatAppService/ListStoreConversations":      {Identities: rpc.CallerStore},
	"/hawkr.chat.v1alpha1.ChatAppService/MarkAllRead":                 {Identities: rpc.CallerBuyer},
	"/hawkr.chat.v1alpha1.ChatAppService/MarkAllStoreRead":            {Identities: rpc.CallerStore},
	"/hawkr.chat.v1alpha1.ChatAppService/MarkConversationRead":        {Identities: rpc.CallerAccount | rpc.CallerBuyer | rpc.CallerStoreOptional},
	"/hawkr.chat.v1alpha1.ChatAppService/SendMessage":                 {Identities: rpc.CallerAccount | rpc.CallerBuyer | rpc.CallerStoreOptional},
	"/hawkr.chat.v1alpha1.ChatAppService/SendMessageToBuyer":          {Identities: rpc.CallerStore},
	"/hawkr.chat.v1alpha1.ChatAppService/SendMessageToStore":          {Identities: rpc.CallerBuyer},
	"/hawkr.chat.v1alpha1.ChatAppService/StreamEvents":                {Identities: rpc.CallerAccount | rpc.CallerBuyer},
	"/hawkr.chat.v1alpha1.ChatAppService/StreamStoreEvents":           {Identities: rpc.CallerAccount | rpc.CallerStore},
}

func init() {
	for procedure, declared := range SellerDeclarations() {
		if access, ok := testAccess[procedure]; ok {
			access.Seller = declared
			testAccess[procedure] = access
		}
	}
}

func accessCtx(method string, ctx context.Context) context.Context {
	for procedure, access := range testAccess {
		if strings.HasSuffix(procedure, "/"+method) {
			return rpc.WithAccess(ctx, procedure, access)
		}
	}
	panic("no access declaration for " + method)
}
