"use client";

import { useTranslations } from "next-intl";
import Button from "@/components/ui/Button";
import { PostPublishStatus } from "@/lib/codemeta/enums";
import { showPostImageRequiredToast } from "./postImageRequirement";
import {
	isExpandingPublishTarget,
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
	const t = useTranslations("seller.posts");
	const target = postPublishToggleTarget(publishStatus);
	if (target === null) return null;

	const expanding = isExpandingPublishTarget(target);
	if (expanding && suspended) return null;

	const imageRequired = expanding && !hasImage;
	const blockedReason = expanding && hidden ? t("takenDownBlocked") : undefined;
	const unavailableReason =
		blockedReason ??
		(imageRequired ? t("imageRequiredBeforePublish") : undefined);
	const label = !expanding
		? t("unpublish")
		: publishStatus === PostPublishStatus.UNPUBLISHED
			? t("republish")
			: t("publish");
	const pendingLabel = expanding ? t("publishing") : t("unpublishing");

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
			loadingReservationLabel={t("unpublishing")}
			title={unavailableReason}
			aria-label={
				unavailableReason
					? t("actionUnavailableLabel", {
							action: label,
							reason: unavailableReason,
						})
					: label
			}
			onClick={() => {
				if (imageRequired) {
					showPostImageRequiredToast(
						t("imageRequired"),
						t("imageRequiredEditFirst"),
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
