import { createClient } from "@connectrpc/connect";
import { ChatAppService } from "@hawkr/api/gen/hawkr/chat/v1alpha1/chat_pb";
import { authedTransport, streamTransport } from "./transport";

export function chatAppClient() {
	return createClient(ChatAppService, authedTransport());
}

export function chatStreamClient() {
	return createClient(ChatAppService, streamTransport());
}
