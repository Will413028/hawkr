import type { PostViewerState } from "@/lib/api/openapi-types";
import type { Comment } from "@/lib/comments/repo";
import type { SellerForumComment } from "@/lib/forum/repo";

export function canEditComment(c: Pick<Comment, "viewerCanEdit">): boolean {
	return c.viewerCanEdit;
}

export function canDeleteComment(c: Pick<Comment, "viewerCanDelete">): boolean {
	return c.viewerCanDelete;
}

export function canReplyToComment(c: Pick<Comment, "viewerCanReply">): boolean {
	return c.viewerCanReply;
}

export function canBlockCommentAuthor(
	c: Pick<Comment, "isMine" | "viewerCanDelete">,
): boolean {
	return !c.isMine && c.viewerCanDelete;
}

export function canBlockForumAuthor(
	c: Pick<SellerForumComment, "isMine" | "viewerCanDelete" | "authorKind">,
): boolean {
	return c.authorKind === "buyer" && canBlockCommentAuthor(c);
}

export function canComposeComment(
	signedIn: boolean,
	viewer: PostViewerState | undefined,
): boolean {
	return signedIn && viewer?.canComment === true;
}

export function storeActorName(
	viewer: PostViewerState | undefined,
): string | undefined {
	return viewer?.actor?.kind === "store" ? viewer.actor.name : undefined;
}
