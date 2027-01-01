"use client";

import { PostStatus } from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import { useTranslations } from "next-intl";
import { formatTaipeiMonthDayTime } from "@/lib/date/taipei";

const PILL =
	"inline-flex items-center gap-1.5 whitespace-nowrap rounded-full px-2 py-0.5 text-[0.6875rem] font-bold";

function Pill({
	tone,
	dot,
	label,
}: {
	tone: string;
	dot: string;
	label: string;
}) {
	return (
		<span className={`${PILL} ${tone}`}>
			<span
				className={`inline-block h-1.5 w-1.5 rounded-full ${dot}`}
				aria-hidden="true"
			/>
			{label}
		</span>
	);
}

export function PostDraftBadge() {
	const t = useTranslations("seller.posts");
	return (
		<Pill
			tone="bg-content2 text-foreground/70"
			dot="bg-foreground/45"
			label={t("badgeDraft")}
		/>
	);
}

export function PostUnpublishedBadge() {
	const t = useTranslations("seller.posts");
	return (
		<Pill
			tone="bg-warning-50 text-warning-700 dark:bg-[#a9842c]/26 dark:text-[#d6c27e]"
			dot="bg-warning-700 dark:bg-[#c7ae62]"
			label={t("badgeUnpublished")}
		/>
	);
}

export function PostScheduledBadge() {
	const t = useTranslations("seller.posts");
	return (
		<Pill
			tone="bg-hkui-primary/12 text-hkui-primary"
			dot="bg-hkui-primary"
			label={t("badgeScheduled")}
		/>
	);
}

export function PostPublishedBadge() {
	const t = useTranslations("seller.posts");
	return (
		<Pill
			tone="bg-hkui-primary/12 text-hkui-primary"
			dot="bg-hkui-primary"
			label={t("badgePublished")}
		/>
	);
}

export function isPostDraft(p: { publishStatus?: PostStatus }): boolean {
	return p.publishStatus === PostStatus.DRAFT;
}

export function isPostUnpublished(p: { publishStatus?: PostStatus }): boolean {
	return p.publishStatus === PostStatus.UNPUBLISHED;
}

export function postScheduleOf(p: {
	publishStatus?: PostStatus;
	scheduledPublishAt?: string;
}): string | undefined {
	return p.publishStatus === PostStatus.PUBLISHED
		? undefined
		: p.scheduledPublishAt;
}

export function PostPublishStatusBadge({
	publishStatus,
	scheduledPublishAt,
	showPublished = false,
	className,
}: {
	publishStatus?: PostStatus;

	scheduledPublishAt?: string;
	showPublished?: boolean;
	className?: string;
}) {
	const t = useTranslations("seller.posts");
	const scheduled = postScheduleOf({ publishStatus, scheduledPublishAt });
	const pill = scheduled ? (
		<>
			<PostScheduledBadge />
			<span className="text-xs text-foreground/60">
				{t("whenScheduled", { time: formatTaipeiMonthDayTime(scheduled) })}
			</span>
		</>
	) : isPostDraft({ publishStatus }) ? (
		<PostDraftBadge />
	) : isPostUnpublished({ publishStatus }) ? (
		<PostUnpublishedBadge />
	) : showPublished && publishStatus === PostStatus.PUBLISHED ? (
		<PostPublishedBadge />
	) : null;
	if (!pill) return null;
	return <div className={className}>{pill}</div>;
}
