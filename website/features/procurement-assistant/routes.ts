export const DEMO_CONVERSATION_ID = "demo";
export const ASSISTANT_DEMO_PATH =
	`/account/messages/assistant/${DEMO_CONVERSATION_ID}` as const;

export const ASSISTANT_LEGACY_LIVE_CONVERSATION_ID = "new";
export const ASSISTANT_LEGACY_LIVE_PATH =
	`/account/messages/assistant/${ASSISTANT_LEGACY_LIVE_CONVERSATION_ID}` as const;
export const ASSISTANT_PROCUREMENT_PATH =
	"/account/messages/assistant/procurement" as const;

export function assistantConversationPath(conversationId: string): string {
	return `/account/messages/assistant/${encodeURIComponent(conversationId)}`;
}

export function isAssistantConversationId(segment: string): boolean {
	return /^\d{1,20}$/.test(segment);
}
