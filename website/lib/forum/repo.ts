import { timestampDate } from "@bufbuild/protobuf/wkt";
import {
	ActorKind,
	CommentState,
	type ForumEntry,
	ForumEntrySchema,
} from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import { fieldMask } from "@hawkr/api/proto/field-mask";
import type { AppLocale } from "@/lib/intl/locales";
import {
	socialAppClient,
	socialPublicClient,
	socialViewerClient,
} from "../connect/social";
import { imageUri } from "../media/image";

export interface SellerForumComment {
	id: string;

	storeId: string;
	parentId?: string | null;
	replyToId?: string | null;

	replyToName?: string;
	isMine: boolean;
	userName: string;
	avatarKey?: string;

	authorKind?: "buyer" | "store";

	authorId?: string;
	content: string;
	replyCount?: number;

	createdAt: number;

	etag?: string;

	state: "visible" | "deleted" | "hidden";
	viewerCanEdit: boolean;
	viewerCanDelete: boolean;
	viewerCanReply: boolean;

	optimistic?: boolean;
}

export interface SellerForumListResult {
	records: SellerForumComment[];

	nextPageToken: string;
	pageSize: number;
}

function forumStateOf(state: CommentState): SellerForumComment["state"] {
	switch (state) {
		case CommentState.VISIBLE:
			return "visible";
		case CommentState.HIDDEN:
			return "hidden";
		default:
			return "deleted";
	}
}

function authorKindOf(entry: ForumEntry): SellerForumComment["authorKind"] {
	switch (entry.author?.kind) {
		case ActorKind.BUYER:
			return "buyer";
		case ActorKind.STORE:
			return "store";
		default:
			return undefined;
	}
}

export function forumEntryFromWire(entry: ForumEntry): SellerForumComment {
	return {
		id: entry.id,
		storeId: entry.storeId,
		parentId: entry.parentId ?? null,
		replyToId: entry.replyToId ?? null,
		isMine: entry.isMine,
		userName: entry.author?.name?.trim() || "匿名",
		avatarKey: imageUri(entry.author?.avatar, "avatar"),
		authorKind: authorKindOf(entry),
		authorId: entry.author?.id || undefined,
		content: entry.body,
		replyCount: Number(entry.replyCount),
		createdAt: entry.createTime
			? timestampDate(entry.createTime).getTime() / 1000
			: 0,
		etag: entry.etag || undefined,
		state: forumStateOf(entry.state),
		viewerCanEdit: entry.viewerCanEdit,
		viewerCanDelete: entry.viewerCanDelete,
		viewerCanReply: entry.viewerCanReply,
	};
}

function withReplyToNames(
	records: SellerForumComment[],
	parentName?: string,
): SellerForumComment[] {
	const nameById = new Map(records.map((c) => [c.id, c.userName]));
	return records.map((c) => {
		if (!c.replyToId) return c;
		const name = nameById.get(c.replyToId) ?? parentName;
		return name ? { ...c, replyToName: name } : c;
	});
}

export interface FetchForumOptions {
	pageToken?: string;
	pageSize?: number;
	signal?: AbortSignal;

	viewer?: boolean;

	locale?: AppLocale;
}

export async function fetchSellerForum(
	storeId: string,
	{
		pageToken = "",
		pageSize = 20,
		signal,
		viewer = false,
	}: FetchForumOptions = {},
): Promise<SellerForumListResult> {
	const client = viewer ? socialViewerClient() : socialPublicClient();
	const res = await client.listForumEntries(
		{ storeId, pageToken, pageSize },
		{ signal },
	);
	const records = res.entries
		.filter((e) => e.state === CommentState.VISIBLE || Number(e.replyCount) > 0)
		.map(forumEntryFromWire);
	return { records, nextPageToken: res.nextPageToken, pageSize };
}

export interface SellerForumThreadResult {
	top: SellerForumListResult;
	replies: SellerForumListResult;
}

export async function fetchSellerForumThread(
	storeId: string,
	threadId: string,
	{ pageSize = 20, signal, viewer = false, locale }: FetchForumOptions = {},
): Promise<SellerForumThreadResult> {
	const client = viewer ? socialViewerClient() : socialPublicClient({ locale });
	const res = await client.getForumThread(
		{ storeId, threadId, pageSize },
		{ signal },
	);
	if (!res.entry) throw new Error("forum thread entry missing");
	const top = forumEntryFromWire(res.entry);
	const replies = withReplyToNames(
		res.replies
			.filter((e) => e.state === CommentState.VISIBLE)
			.map(forumEntryFromWire),
		top.userName,
	);
	return {
		top: { records: [top], nextPageToken: "", pageSize },
		replies: { records: replies, nextPageToken: res.nextPageToken, pageSize },
	};
}

export async function fetchSellerForumReplies(
	storeId: string,
	parentId: string,
	{
		pageToken = "",
		pageSize = 20,
		parentName,
		signal,
	}: FetchForumOptions & { parentName?: string } = {},
): Promise<SellerForumListResult> {
	const res = await socialViewerClient().listForumEntries(
		{ storeId, parentId, pageToken, pageSize },
		{ signal },
	);
	const records = withReplyToNames(
		res.entries
			.filter((e) => e.state === CommentState.VISIBLE)
			.map(forumEntryFromWire),
		parentName,
	);
	return { records, nextPageToken: res.nextPageToken, pageSize };
}

export async function createSellerForumComment(
	storeId: string,
	content: string,
	requestId: string = crypto.randomUUID(),
): Promise<SellerForumComment> {
	const res = await socialAppClient().createForumEntry({
		storeId,
		body: content,
		requestId,
	});
	if (!res.entry) throw new Error("forum entry missing");
	return forumEntryFromWire(res.entry);
}

export async function replySellerForumComment(
	storeId: string,
	parentId: string,
	replyToId: string,
	content: string,
	requestId: string = crypto.randomUUID(),
): Promise<SellerForumComment> {
	const res = await socialAppClient().createForumEntry({
		storeId,
		body: content,
		parentId,
		replyToId,
		requestId,
	});
	if (!res.entry) throw new Error("forum entry missing");
	return forumEntryFromWire(res.entry);
}

export async function updateSellerForumComment(
	entryId: string,
	content: string,
	etag: string,
): Promise<SellerForumComment> {
	const res = await socialAppClient().updateForumEntry({
		entry: { id: entryId, body: content, etag },
		updateMask: fieldMask(ForumEntrySchema, ["body"]),
	});
	if (!res.entry) throw new Error("forum entry missing");
	return forumEntryFromWire(res.entry);
}

export async function deleteSellerForumComment(
	entryId: string,
	etag?: string,
): Promise<void> {
	await socialAppClient().deleteForumEntry({ entryId, etag: etag ?? "" });
}
