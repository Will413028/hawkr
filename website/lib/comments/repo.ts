import { timestampDate } from "@bufbuild/protobuf/wkt";
import {
	CommentSchema,
	CommentState,
	type Comment as WireComment,
} from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import { fieldMask } from "@hawkr/api/proto/field-mask";
import { socialAppClient, socialViewerClient } from "../connect/social";
import { imageUri } from "../media/image";

export interface Comment {
	id: string;
	postId: string;
	parentId?: string | null;
	replyToId?: string | null;

	replyToName?: string;

	isMine: boolean;
	userName: string;

	avatarKey?: string;
	content: string;
	likeCount?: number;
	replyCount?: number;
	isLiked?: boolean;

	createdAt: number;

	etag?: string;

	state: "visible" | "deleted" | "hidden";
	viewerCanEdit: boolean;
	viewerCanDelete: boolean;
	viewerCanReply: boolean;

	optimistic?: boolean;
}

export interface CommentListResult {
	records: Comment[];

	nextPageToken: string;
	pageSize: number;
}

function stateOf(state: CommentState): Comment["state"] {
	switch (state) {
		case CommentState.VISIBLE:
			return "visible";
		case CommentState.HIDDEN:
			return "hidden";
		default:
			return "deleted";
	}
}

export function commentFromWire(wire: WireComment): Comment {
	return {
		id: wire.id,
		postId: wire.postId,
		parentId: wire.parentId ?? null,
		replyToId: wire.replyToId ?? null,
		isMine: wire.isMine,
		userName: wire.author?.name?.trim() || "匿名",
		avatarKey: imageUri(wire.author?.avatar, "avatar"),
		content: wire.body,
		likeCount: Number(wire.likeCount),
		replyCount: Number(wire.replyCount),
		isLiked: wire.viewerLiked,
		createdAt: wire.createTime
			? timestampDate(wire.createTime).getTime() / 1000
			: 0,
		etag: wire.etag || undefined,
		state: stateOf(wire.state),
		viewerCanEdit: wire.viewerCanEdit,
		viewerCanDelete: wire.viewerCanDelete,
		viewerCanReply: wire.viewerCanReply,
	};
}

function withReplyToNames(records: Comment[], parentName?: string): Comment[] {
	const nameById = new Map(
		records.filter((c) => c.state === "visible").map((c) => [c.id, c.userName]),
	);
	return records.map((c) => {
		if (!c.replyToId) return c;
		const name = nameById.get(c.replyToId) ?? parentName;
		return name ? { ...c, replyToName: name } : c;
	});
}

function keepable(c: Comment): boolean {
	return c.state === "visible" || (c.replyCount ?? 0) > 0;
}

export const COMMENT_PAGE_SIZE = 20;

export async function fetchPostComments(
	postId: string,
	{
		pageToken = "",
		pageSize = COMMENT_PAGE_SIZE,
		signal,
	}: { pageToken?: string; pageSize?: number; signal?: AbortSignal } = {},
): Promise<CommentListResult> {
	const res = await socialViewerClient().listComments(
		{ postId, pageSize, pageToken },
		{ signal },
	);
	return {
		records: res.comments.map(commentFromWire).filter(keepable),
		nextPageToken: res.nextPageToken,
		pageSize,
	};
}

export async function fetchCommentReplies(
	postId: string,
	parentId: string,
	{
		pageToken = "",
		pageSize = COMMENT_PAGE_SIZE,
		parentName,
		signal,
	}: {
		pageToken?: string;
		pageSize?: number;

		parentName?: string;
		signal?: AbortSignal;
	} = {},
): Promise<CommentListResult> {
	const res = await socialViewerClient().listComments(
		{ postId, parentId, pageSize, pageToken },
		{ signal },
	);
	const records = withReplyToNames(
		res.comments.map(commentFromWire).filter((c) => c.state === "visible"),
		parentName,
	);
	return { records, nextPageToken: res.nextPageToken, pageSize };
}

export async function createComment(
	postId: string,
	body: {
		content: string;

		requestId: string;
		parentId?: string;
		replyToId?: string;
	},
): Promise<Comment> {
	const res = await socialAppClient().createComment({
		postId,
		body: body.content,
		requestId: body.requestId,
		...(body.parentId ? { parentId: body.parentId } : {}),
		...(body.replyToId ? { replyToId: body.replyToId } : {}),
	});
	if (!res.comment) throw new Error("comment missing");
	return commentFromWire(res.comment);
}

export async function deleteComment(
	commentId: string,
	etag?: string,
): Promise<void> {
	await socialAppClient().deleteComment({ commentId, etag: etag ?? "" });
}

export async function updateComment(
	commentId: string,
	content: string,
	etag: string,
): Promise<Comment> {
	const res = await socialAppClient().updateComment({
		comment: { id: commentId, body: content, etag },
		updateMask: fieldMask(CommentSchema, ["body"]),
	});
	if (!res.comment) throw new Error("comment missing");
	return commentFromWire(res.comment);
}

export async function setCommentLiked(
	commentId: string,
	liked: boolean,
): Promise<{ liked: boolean }> {
	const client = socialAppClient();
	if (liked) await client.likeComment({ commentId });
	else await client.unlikeComment({ commentId });
	return { liked };
}
