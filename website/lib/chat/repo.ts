import { chatAppClient } from "@/lib/connect/chat";
import { conversationFromProto, messageFromProto } from "./map";
import type { ChatMessage, ChatSide, Conversation } from "./types";

type Client = () => ReturnType<typeof chatAppClient>;

export const CONVERSATIONS_PAGE_SIZE = 50;
const CONVERSATIONS_MAX_PAGES = 10;

export const MESSAGES_PAGE_SIZE = 50;

export async function listConversations(
	side: ChatSide,
	client: Client = chatAppClient,
): Promise<Conversation[]> {
	const out: Conversation[] = [];
	let pageToken = "";
	for (let page = 0; page < CONVERSATIONS_MAX_PAGES; page++) {
		const req = { pageSize: CONVERSATIONS_PAGE_SIZE, pageToken };
		const res =
			side === "store"
				? await client().listStoreConversations(req)
				: await client().listConversations(req);
		out.push(...res.conversations.map((c) => conversationFromProto(c, side)));
		pageToken = res.nextPageToken;
		if (!pageToken) break;
	}
	return out;
}

export interface MessagePage {
	messages: ChatMessage[];
	hasMore: boolean;
	peerReadSeq: number;
}

export async function listLatestMessages(
	conversationId: string,
	client: Client = chatAppClient,
): Promise<MessagePage> {
	const res = await client().listMessages({
		conversationId,
		pageSize: MESSAGES_PAGE_SIZE,
	});
	return {
		messages: res.messages.map(messageFromProto).reverse(),
		hasMore: res.hasMore,
		peerReadSeq: Number(res.peerReadSeq),
	};
}

export async function listMessagesAfter(
	conversationId: string,
	afterSeq: number,
	client: Client = chatAppClient,
): Promise<MessagePage> {
	const res = await client().listMessages({
		conversationId,
		pageSize: MESSAGES_PAGE_SIZE,
		afterSeq: BigInt(afterSeq),
	});
	return {
		messages: res.messages.map(messageFromProto),
		hasMore: res.hasMore,
		peerReadSeq: Number(res.peerReadSeq),
	};
}

export type OutgoingContent =
	| { kind: "text"; text: string }
	| { kind: "image"; stagedToken: string };

function contentOf(c: OutgoingContent) {
	return c.kind === "text"
		? { content: { case: "text" as const, value: c.text } }
		: { content: { case: "imageStagedToken" as const, value: c.stagedToken } };
}

export interface SendTarget {
	side: ChatSide;

	conversationId?: string;

	peerId: string;
}

export async function sendMessage(
	target: SendTarget,
	content: OutgoingContent,
	requestId: string,
	client: Client = chatAppClient,
): Promise<ChatMessage> {
	const body = { requestId, content: contentOf(content) };
	let res: { message?: Parameters<typeof messageFromProto>[0] };
	if (target.conversationId) {
		res = await client().sendMessage({
			conversationId: target.conversationId,
			...body,
		});
	} else if (target.side === "store") {
		res = await client().sendMessageToBuyer({
			buyerId: target.peerId,
			...body,
		});
	} else {
		res = await client().sendMessageToStore({
			storeId: target.peerId,
			...body,
		});
	}
	if (!res.message) throw new Error("chat: send returned no message");
	return messageFromProto(res.message);
}

export async function markConversationRead(
	conversationId: string,
	uptoSeq: number,
	client: Client = chatAppClient,
): Promise<void> {
	await client().markConversationRead({
		conversationId,
		uptoSeq: BigInt(uptoSeq),
	});
}

export async function markAllRead(
	side: ChatSide,
	client: Client = chatAppClient,
): Promise<void> {
	if (side === "store") await client().markAllStoreRead({});
	else await client().markAllRead({});
}

export async function fetchUnreadCount(
	side: ChatSide,
	client: Client = chatAppClient,
): Promise<number> {
	const res =
		side === "store"
			? await client().getStoreUnreadCount({})
			: await client().getUnreadCount({});
	return Number(res.unreadCount);
}

export async function fetchPresence(
	side: ChatSide,
	conversationIds: string[],
	client: Client = chatAppClient,
): Promise<Map<string, boolean>> {
	const req = { conversationIds };
	const res =
		side === "store"
			? await client().getStorePresence(req)
			: await client().getPresence(req);
	return new Map(res.presences.map((p) => [p.conversationId, p.online]));
}
