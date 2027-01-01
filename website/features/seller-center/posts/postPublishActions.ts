import { PostStatus } from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import type { PostPublishTarget } from "@/lib/seller/repo";

export type { PostPublishTarget };

export function postPublishToggleTarget(
	publishStatus?: PostStatus,
): PostPublishTarget | null {
	switch (publishStatus) {
		case PostStatus.DRAFT:
		case PostStatus.UNPUBLISHED:
			return PostStatus.PUBLISHED;
		case PostStatus.PUBLISHED:
			return PostStatus.UNPUBLISHED;
		default:
			return null;
	}
}

export function isExpandingPublishTarget(target: PostPublishTarget): boolean {
	return target === PostStatus.PUBLISHED;
}
