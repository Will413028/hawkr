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

export const POST_PUBLISH_ACTION_LABEL: Record<PostPublishTarget, string> = {
	[PostPublishStatus.PUBLISHED]: "發布",
	[PostPublishStatus.UNPUBLISHED]: "下架",
};

export const POST_PUBLISH_PENDING_LABEL: Record<PostPublishTarget, string> = {
	[PostPublishStatus.PUBLISHED]: "發布中…",
	[PostPublishStatus.UNPUBLISHED]: "下架中…",
};

export const POST_PUBLISH_SCHEDULED_CONFIRM_TEXT =
	"這則動態已排程，現在發布會取消排程。";

export function postPublishConfirmText(
	target: PostPublishTarget,
	scheduled: boolean,
): string {
	const base = POST_PUBLISH_CONFIRM_TEXT[target];
	return scheduled && isExpandingPublishTarget(target)
		? `${base}\n${POST_PUBLISH_SCHEDULED_CONFIRM_TEXT}`
		: base;
}

export const POST_PUBLISH_CONFIRM_TEXT: Record<PostPublishTarget, string> = {
	[PostPublishStatus.PUBLISHED]: "發布這則動態？發布後買家會在動態牆看到它。",
	[PostPublishStatus.UNPUBLISHED]:
		"下架這則動態？內容會保留，但買家不再看得到。下架後可以再次發布，但無法改回「未發布」。",
};
