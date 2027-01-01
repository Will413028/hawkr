import { PostStatus } from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import type { PostListItem } from "@/lib/api/openapi-types";
import { isPostHidden } from "./postHidden";

export type PostCommentsNotice =
	"store-not-public" | "unpublished" | "platform-takedown";

export function postCommentsNotice(
	post: Pick<PostListItem, "hiddenAt" | "publishStatus" | "takedownMeasureId">,
	storePublic: boolean | undefined,
): PostCommentsNotice | null {
	if (isPostHidden(post)) return "platform-takedown";
	if (storePublic === false) return "store-not-public";
	if (post.publishStatus === PostStatus.UNPUBLISHED) return "unpublished";
	return null;
}

export const POST_COMMENTS_NOTICE_KEY = {
	"store-not-public": "storeNotPublic",
	unpublished: "unpublished",
	"platform-takedown": "platformTakedown",
} as const satisfies Record<PostCommentsNotice, string>;
