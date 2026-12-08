export type ChatSide = "buyer" | "store";

export type ChatMessageKind = "text" | "image" | "unsupported";

export interface ChatMessage {
	id: string;
	conversationId: string;

	seq: number | null;
	sender: ChatSide;
	kind: ChatMessageKind;
	text?: string;

	imageUrl?: string;

	hidden: boolean;

	erased: boolean;
	timeMs: number;
}

export interface ChatPreview {
	kind: ChatMessageKind;
	text?: string;
	hidden: boolean;
	erased: boolean;
	sender: ChatSide;
}

export interface Conversation {
	id: string;

	targetUserId: string;

	targetNickname: string;

	targetDeleted?: boolean;

	targetAvatar?: string;

	logo_url?: string;

	storeCode?: string;
	preview?: ChatPreview;
	lastMessageTimeMs: number;
	unreadCount: number;

	peerReadSeq: number;
}

export type ConnectionState =
	| "disconnected"
	| "connecting"
	| "connected"
	| "reconnecting";
