import { PostPublishStatus } from "@/lib/codemeta/enums";
import type { PostPublishTarget } from "@/lib/seller/repo";

export type { PostPublishTarget };

export function postPublishToggleTarget(
	publishStatus?: string,
): PostPublishTarget | null {
	switch (publishStatus) {
		case PostPublishStatus.DRAFT:
		case PostPublishStatus.UNPUBLISHED:
			return PostPublishStatus.PUBLISHED;
		case PostPublishStatus.PUBLISHED:
			return PostPublishStatus.UNPUBLISHED;
		default:
			return null;
	}
}

export function isExpandingPublishTarget(target: PostPublishTarget): boolean {
	return target === PostPublishStatus.PUBLISHED;
}
