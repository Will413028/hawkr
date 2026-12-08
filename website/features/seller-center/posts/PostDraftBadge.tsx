import {
	POST_PUBLISH_STATUS_LABEL,
	PostPublishStatus,
} from "@/lib/codemeta/enums";
import { formatTaipeiDateTime } from "@/lib/date/taipei";

export function PostDraftBadge() {
	return (
		<span className="inline-flex items-center gap-1.5 whitespace-nowrap rounded-full bg-content2 px-2 py-0.5 text-[0.6875rem] font-bold text-foreground/70">
			<span
				className="inline-block h-1.5 w-1.5 rounded-full bg-foreground/45"
				aria-hidden="true"
			/>
			{POST_PUBLISH_STATUS_LABEL[PostPublishStatus.DRAFT]}
		</span>
	);
}

export function PostUnpublishedBadge() {
	return (
		<span className="inline-flex items-center gap-1.5 whitespace-nowrap rounded-full bg-warning-50 px-2 py-0.5 text-[0.6875rem] font-bold text-warning-700 dark:bg-[#a9842c]/26 dark:text-[#d6c27e]">
			<span
				className="inline-block h-1.5 w-1.5 rounded-full bg-warning-700 dark:bg-[#c7ae62]"
				aria-hidden="true"
			/>
			{POST_PUBLISH_STATUS_LABEL[PostPublishStatus.UNPUBLISHED]}
		</span>
	);
}

export function isPostDraft(p: { publishStatus?: string }): boolean {
	return p.publishStatus === PostPublishStatus.DRAFT;
}

export function isPostUnpublished(p: { publishStatus?: string }): boolean {
	return p.publishStatus === PostPublishStatus.UNPUBLISHED;
}

export function PostPublishStatusBadge({
	publishStatus,
	scheduledPublishAt,
	className,
}: {
	publishStatus?: string;

	scheduledPublishAt?: string;
	className?: string;
}) {
	const scheduledText = scheduledPublishAt
		? formatTaipeiDateTime(scheduledPublishAt)
		: "";
	const pill = isPostDraft({ publishStatus }) ? (
		<>
			<PostDraftBadge />
			{scheduledText ? (
				<span className="text-xs text-foreground/60">
					排程於 {scheduledText} 發布
				</span>
			) : null}
		</>
	) : isPostUnpublished({ publishStatus }) ? (
		<PostUnpublishedBadge />
	) : null;
	if (!pill) return null;
	return <div className={className}>{pill}</div>;
}
