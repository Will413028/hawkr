export const DEMO_CONVERSATION_ID = "demo";
export const ASSISTANT_DEMO_PATH =
	`/account/messages/assistant/${DEMO_CONVERSATION_ID}` as const;

export const ASSISTANT_LEGACY_LIVE_CONVERSATION_ID = "new";
export const ASSISTANT_LEGACY_LIVE_PATH =
	`/account/messages/assistant/${ASSISTANT_LEGACY_LIVE_CONVERSATION_ID}` as const;
export const ASSISTANT_PROCUREMENT_PATH =
	"/account/messages/assistant/procurement" as const;

const CONVERSATION_ID_PATTERN =
	/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export function assistantConversationPath(conversationId: string): string {
	return `/account/messages/assistant/${encodeURIComponent(conversationId)}`;
}

export function isAssistantConversationId(segment: string): boolean {
	return CONVERSATION_ID_PATTERN.test(segment);
}

export function assistantReturnPath(
	conversationId: string | null,
	requestId: string | null,
): string {
	if (conversationId) return assistantConversationPath(conversationId);
	if (!requestId) return ASSISTANT_PROCUREMENT_PATH;
	return `${ASSISTANT_PROCUREMENT_PATH}?requestId=${encodeURIComponent(requestId)}`;
}
