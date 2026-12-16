export interface ConversationRangeInput {
	visible: number;

	loaded: number;

	maybeTruncated: boolean;
}

export function conversationRangeLabel({
	visible,
	loaded,
	maybeTruncated,
}: ConversationRangeInput): string | null {
	if (visible <= 0) return null;
	return `顯示 1 - ${visible} / ${loaded}${maybeTruncated ? "+" : ""}`;
}
