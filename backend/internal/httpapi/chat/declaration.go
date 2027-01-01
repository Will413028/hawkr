package chat

import (
	"google.golang.org/protobuf/reflect/protoreflect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/chat/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/chat/v1/chatv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

const buyerOnlyReason = "只有買家身分能做的動作（店家有對應的店家版方法），沒有賣家能力可宣告"

var declarations = map[string]rpc.SellerAccess{
	chatv1connect.ChatAppServiceListStoreConversationsProcedure:      rpc.InModule(seller.CapChatRead),
	chatv1connect.ChatAppServiceGetStoreConversationByBuyerProcedure: rpc.InModule(seller.CapChatRead),
	chatv1connect.ChatAppServiceMarkAllStoreReadProcedure:            rpc.InModule(seller.CapChatRead),
	chatv1connect.ChatAppServiceGetStoreUnreadCountProcedure:         rpc.InModule(seller.CapChatRead),
	chatv1connect.ChatAppServiceGetStorePresenceProcedure:            rpc.InModule(seller.CapChatRead),
	chatv1connect.ChatAppServiceStreamStoreEventsProcedure:           rpc.InModule(seller.CapChatRead),
	chatv1connect.ChatAppServiceSendMessageToBuyerProcedure:          rpc.InModule(seller.CapChatSend),

	chatv1connect.ChatAppServiceListMessagesProcedure:         rpc.InModule(seller.CapChatRead),
	chatv1connect.ChatAppServiceMarkConversationReadProcedure: rpc.InModule(seller.CapChatRead),
	chatv1connect.ChatAppServiceSendMessageProcedure:          rpc.InModule(seller.CapChatSend),

	chatv1connect.ChatAppServiceListConversationsProcedure:  rpc.Exempt(buyerOnlyReason),
	chatv1connect.ChatAppServiceSendMessageToStoreProcedure: rpc.Exempt(buyerOnlyReason),
	chatv1connect.ChatAppServiceMarkAllReadProcedure:        rpc.Exempt(buyerOnlyReason),
	chatv1connect.ChatAppServiceGetUnreadCountProcedure:     rpc.Exempt(buyerOnlyReason),
	chatv1connect.ChatAppServiceGetPresenceProcedure:        rpc.Exempt(buyerOnlyReason),
	chatv1connect.ChatAppServiceStreamEventsProcedure:       rpc.Exempt(buyerOnlyReason),
}

func SellerDeclarations() map[string]rpc.SellerAccess {
	return rpc.SellerAccessTable(declarations)
}

func serviceDescriptor() protoreflect.ServiceDescriptor {
	return pb.File_hawkr_chat_v1_chat_proto.Services().ByName("ChatAppService")
}
