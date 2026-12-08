"use client";

import Button from "@/components/ui/Button";
import { PostPublishStatus } from "@/lib/codemeta/enums";
import {
	POST_IMAGE_REQUIRED_MESSAGE,
	showPostImageRequiredToast,
} from "./postImageRequirement";
import {
	isExpandingPublishTarget,
	POST_PUBLISH_ACTION_LABEL,
	POST_PUBLISH_PENDING_LABEL,
	type PostPublishTarget,
	postPublishToggleTarget,
} from "./postPublishActions";

export interface PostPublishControlProps {
	publishStatus?: string;

	hidden?: boolean;

	suspended?: boolean;

	hasImage: boolean;
	busy?: boolean;
	onToggle: (target: PostPublishTarget) => void;
}

export default function PostPublishControl({
	publishStatus,
	hidden = false,
	suspended = false,
	hasImage,
	busy = false,
	onToggle,
}: PostPublishControlProps) {
	const target = postPublishToggleTarget(publishStatus);
	if (target === null) return null;

	const expanding = isExpandingPublishTarget(target);
	if (expanding && suspended) return null;

	const imageRequired = expanding && !hasImage;
	const blockedReason =
		expanding && hidden ? "已被平台下架，發布後買家仍看不到" : undefined;
	const unavailableReason =
		blockedReason ??
		(imageRequired ? `${POST_IMAGE_REQUIRED_MESSAGE}後再發布` : undefined);
	const label = POST_PUBLISH_ACTION_LABEL[target];
	const pendingLabel = POST_PUBLISH_PENDING_LABEL[target];

	return (
		<Button
			type="button"
			className="post-publish-control"
			variant="bordered"
			color={expanding && !imageRequired ? "primary" : "default"}
			size="sm"
			disabled={busy || Boolean(blockedReason)}
			aria-disabled={imageRequired || undefined}
			data-image-required={imageRequired || undefined}
			isLoading={busy}
			loadingLabel={pendingLabel}
			loadingReservationLabel={
				POST_PUBLISH_PENDING_LABEL[PostPublishStatus.UNPUBLISHED]
			}
			title={unavailableReason}
			aria-label={
				unavailableReason ? `${label}（${unavailableReason}）` : label
			}
			onClick={() => {
				if (imageRequired) {
					showPostImageRequiredToast(
						"請先編輯貼文並加入至少 1 張照片，再回來發布。",
					);
					return;
				}
				onToggle(target);
			}}
		>
			{label}
		</Button>
	);
}
