"use client";

import { SellerCapability } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { useInfiniteQuery, useMutation, useQuery } from "@tanstack/react-query";
import { useTranslations } from "next-intl";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import AppImage from "@/components/shared/AppImage";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import { useSellerIdentity } from "@/components/shared/useSellerIdentity";
import Button from "@/components/ui/Button";
import { PostImageIcon } from "@/features/feed/components/PostMetricIcons";
import {
	SellerEmptyState,
	SellerPostsSkeleton,
} from "@/features/seller-center";
import {
	SellerMobileDisclosureIcon,
	SellerMobileDisclosureList,
} from "@/features/seller-center/components/SellerMobileDisclosureList";
import { SellerMobileDisclosureSkeleton } from "@/features/seller-center/components/SellerPageSkeletons";
import SellerPostDetailModal from "@/features/seller-center/posts/SellerPostDetailModal";
import type { MyPostDetail, PostListItem } from "@/lib/api/openapi-types";
import { PostPublishStatus } from "@/lib/codemeta/enums";
import { actionErrorText } from "@/lib/connect/error-text";
import { formatTaipeiDate } from "@/lib/date/taipei";
import { useRefreshSellerPosts } from "@/lib/hooks/useSellerPosts";
import { useSellerSelf } from "@/lib/hooks/useSellerSelf";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { postCardPresetForMedia } from "@/lib/media/cdn";
import type { PostListFilter } from "@/lib/posts/owner";
import { capabilityStatus, storeIdOf } from "@/lib/seller/store";
import { useSellerDataScope } from "@/lib/seller-data/scope";
import { PostPublishStatusBadge, postScheduleOf } from "./PostDraftBadge";
import { PostHiddenBadge } from "./PostHiddenBadge";
import PostPublishControl from "./PostPublishControl";
import { isPostHidden } from "./postHidden";
import type { PostPublishTarget } from "./postPublishActions";
import RescheduleDialog from "./RescheduleDialog";
import { useSellerPostsViewport } from "./useSellerPostsViewport";

const PAGE_SIZE = 50;

const FILTERS = [
	{ key: "all", label: "filterAll" },
	{ key: "published", label: "filterPublished" },
	{ key: "scheduled", label: "filterScheduled" },
	{ key: "draft", label: "filterDraft" },
	{ key: "unpublished", label: "filterUnpublished" },
] as const;

type PostCommand =
	| { kind: "publish"; post: PostListItem; target: PostPublishTarget }
	| { kind: "reschedule"; post: PostListItem; publishTime: Date }
	| { kind: "cancelSchedule"; post: PostListItem }
	| { kind: "delete"; post: PostListItem };

const PlusIcon = () => <AppIcon name="plus" size={17} />;

function formatCount(value?: number | null): string {
	const n = Number(value ?? 0);
	if (n >= 10000) return `${(n / 10000).toFixed(1)}萬`;
	if (n >= 1000) return `${(n / 1000).toFixed(1)}k`;
	return n.toLocaleString();
}

function detailToListItem(d: MyPostDetail): PostListItem {
	return {
		id: d.id,
		sellerId: d.sellerId,
		storeCode: "",
		sellerName: d.sellerName,
		logoKey: d.logoKey,
		content: d.content ?? "",
		imageKeys: d.imageKeys ?? [],
		tags: d.tags ?? [],
		product: d.products?.[0] ?? null,
		commentCount: d.commentCount,
		likeCount: d.likeCount,
		shareCount: d.shareCount,
		viewCount: d.viewCount,
		isLiked: d.isLiked,
		createdAt: d.createdAt,
		hiddenAt: d.hiddenAt,
		hiddenReason: d.hiddenReason,
		takedownMeasureId: d.takedownMeasureId,
		publishStatus: d.publishStatus,
		scheduledPublishAt: d.scheduledPublishAt,
		etag: d.etag,
		viewer: d.viewer,
	};
}

function PostStat({
	icon,
	label,
	value,
}: {
	icon: React.ReactNode;
	label: string;
	value?: number | null;
}) {
	return (
		<span
			className="seller-posts__stat"
			title={`${label} ${formatCount(value)}`}
		>
			<span className="sr-only">{label}</span>
			<span className="seller-posts__stat-icon">{icon}</span>
			<span>{formatCount(value)}</span>
		</span>
	);
}

function postKey(post: PostListItem): string {
	return String(post.id);
}

function postFirstLine(post: PostListItem): string {
	return post.content?.trim().split(/\r?\n/, 1)[0]?.trim() ?? "";
}

function MobilePostThumbnail({
	post,
	enabled,
}: {
	post: PostListItem;
	enabled: boolean;
}) {
	const t = useTranslations("seller.posts");
	const imageKey = post.imageKeys[0];
	if (!imageKey || !enabled) {
		return <SellerMobileDisclosureIcon name="image" />;
	}

	return (
		<AppImage
			src={imageKey}
			preset={postCardPresetForMedia(imageKey)}
			alt=""
			width={32}
			height={32}
			sizes="32px"
			loading="eager"
			className="size-full object-cover"
			fallbackLabel={t("imageFallback")}
		/>
	);
}

export default function SellerPostsClient() {
	const scope = useSellerDataScope();
	const errorDefaults = useDefaultErrorText();
	const { data: seller, loading: sellerLoading } = useSellerSelf();
	const { isSuspended } = useSellerIdentity();
	const t = useTranslations("seller.posts");
	const refreshPosts = useRefreshSellerPosts();
	const marketing = capabilityStatus(seller, SellerCapability.MARKETING);
	const writeLocked =
		isSuspended || (marketing !== undefined && !marketing.active);
	const canWrite = scope.hasCapability("posts.write");
	const canPublish = scope.hasCapability("posts.publish");
	const canDelete = scope.hasCapability("posts.delete");
	const sellerId = scope.ownerStoreId ?? storeIdOf(seller);
	const postsHref = scope.workspaceBase
		? `${scope.workspaceBase}/posts`
		: "/seller-center/posts";
	const composeHref = `${postsHref}/new`;
	const [filter, setFilter] = React.useState<PostListFilter>("all");
	const [actionError, setActionError] = React.useState<string | null>(null);
	const [rescheduling, setRescheduling] = React.useState<PostListItem | null>(
		null,
	);
	const [activePostId, setActivePostId] = React.useState<
		number | string | null
	>(null);
	const imageViewport = useSellerPostsViewport();
	const showDesktopMedia = imageViewport === "desktop";
	const showMobileMedia = imageViewport === "mobile";
	const readable = scope.canRead("posts", Boolean(sellerId));

	const query = useInfiniteQuery({
		queryKey: scope.keys.posts(sellerId ?? "none", {
			pageSize: PAGE_SIZE,
			filter,
		}),
		queryFn: ({ pageParam }) =>
			scope.repos.posts.fetchSellerPosts(sellerId, {
				pageSize: PAGE_SIZE,
				filter,
				pageToken: pageParam,
			}),
		initialPageParam: "",
		getNextPageParam: (last) => last.nextPageToken || undefined,
		enabled: readable,
	});
	const countsQuery = useQuery({
		queryKey: scope.keys.posts(sellerId ?? "none", { kind: "counts" }),
		queryFn: () => scope.repos.posts.fetchPostCounts(),
		enabled: readable,
	});
	const counts = countsQuery.data;
	const pages = query.data?.pages;
	const items = React.useMemo(
		() => pages?.flatMap((page) => page.items) ?? [],
		[pages],
	);
	const loading = sellerLoading || query.isLoading;
	const error =
		actionError ??
		(query.error ? actionErrorText(query.error, errorDefaults) : null);

	const [deepLinkPost, setDeepLinkPost] = React.useState<PostListItem | null>(
		null,
	);
	const deepLinkDoneRef = React.useRef(false);
	React.useEffect(() => {
		if (deepLinkDoneRef.current || typeof window === "undefined") return;
		if (query.isLoading) return;
		const targetPost = new URLSearchParams(window.location.search).get("post");
		if (!targetPost) {
			deepLinkDoneRef.current = true;
			return;
		}
		deepLinkDoneRef.current = true;
		const match = items.find((p) => String(p.id) === targetPost);
		if (match) {
			setActivePostId(match.id);
			return;
		}
		let cancelled = false;
		scope.repos.posts
			.fetchSellerPostDetail(targetPost)
			.then((detail) => {
				if (!cancelled) setDeepLinkPost(detailToListItem(detail));
			})
			.catch(() => {});
		return () => {
			cancelled = true;
		};
	}, [query.isLoading, items, scope.repos.posts]);

	const commandMutation = useMutation({
		mutationFn: (command: PostCommand) => {
			const { id, etag } = command.post;
			switch (command.kind) {
				case "publish":
					return scope.repos.posts.setSellerPostPublishStatus(
						id,
						command.target,
						etag,
					);
				case "reschedule":
					return scope.repos.posts.scheduleSellerPost(
						id,
						command.publishTime,
						etag,
					);
				case "cancelSchedule":
					return scope.repos.posts.cancelSellerPostSchedule(id, etag);
				case "delete":
					return scope.repos.posts.deleteSellerPost(id, etag);
			}
		},
		onMutate: () => setActionError(null),
		onSuccess: () => {
			setRescheduling(null);
			return refreshPosts();
		},
		onError: (e) => {
			setRescheduling(null);
			setActionError(actionErrorText(e, errorDefaults));
			return refreshPosts();
		},
	});
	const busyOn = (post: PostListItem, kind: PostCommand["kind"]) =>
		commandMutation.isPending &&
		commandMutation.variables?.post.id === post.id &&
		commandMutation.variables.kind === kind;

	const handleTogglePublish = (
		post: PostListItem,
		target: PostPublishTarget,
	) => {
		const text =
			target === PostPublishStatus.PUBLISHED
				? t("confirmPublish")
				: t("confirmUnpublish");
		if (!window.confirm(text)) return;
		commandMutation.mutate({ kind: "publish", post, target });
	};

	const handleDelete = (post: PostListItem) => {
		if (!window.confirm(t("confirmDelete"))) return;
		commandMutation.mutate({ kind: "delete", post });
	};

	const rowActions = (post: PostListItem) => {
		const scheduled = Boolean(postScheduleOf(post));
		return (
			<>
				{canPublish && scheduled ? (
					<>
						<Button
							type="button"
							variant="bordered"
							size="sm"
							disabled={writeLocked || commandMutation.isPending}
							onClick={() => setRescheduling(post)}
						>
							{t("reschedule")}
						</Button>
						<Button
							type="button"
							variant="bordered"
							size="sm"
							disabled={commandMutation.isPending}
							isLoading={busyOn(post, "cancelSchedule")}
							loadingLabel={t("cancellingSchedule")}
							onClick={() =>
								commandMutation.mutate({ kind: "cancelSchedule", post })
							}
						>
							{t("cancelSchedule")}
						</Button>
					</>
				) : null}
				{canPublish && !scheduled ? (
					<PostPublishControl
						publishStatus={post.publishStatus}
						hidden={isPostHidden(post)}
						suspended={writeLocked}
						hasImage={Boolean(post.imageKeys[0])}
						busy={busyOn(post, "publish")}
						onToggle={(target) => handleTogglePublish(post, target)}
					/>
				) : null}
				{canWrite ? (
					<Button
						variant="bordered"
						size="sm"
						href={`${postsHref}/${post.id}/edit`}
						disabled={writeLocked}
					>
						{t("edit")}
					</Button>
				) : null}
				{canDelete ? (
					<Button
						type="button"
						variant="bordered"
						color="danger"
						size="sm"
						disabled={commandMutation.isPending}
						onClick={() => handleDelete(post)}
					>
						{t("delete")}
					</Button>
				) : null}
			</>
		);
	};

	const statusBadge = (post: PostListItem, className: string) => {
		if (isPostHidden(post)) {
			return (
				<div className={className}>
					<PostHiddenBadge />
					{post.hiddenReason ? (
						<span className="truncate text-xs text-danger-700/80 dark:text-[#e6b8a6]/80">
							{post.hiddenReason}
						</span>
					) : null}
				</div>
			);
		}
		const edited = formatTaipeiDate(post.updatedAt);
		return (
			<div className={className}>
				<PostPublishStatusBadge
					publishStatus={post.publishStatus}
					scheduledPublishAt={post.scheduledPublishAt}
					showPublished
					className="flex items-center gap-2"
				/>
				{postScheduleOf(post) ? null : (
					<span className="text-xs text-foreground/60">
						{post.publishStatus === PostPublishStatus.PUBLISHED
							? formatTaipeiDate(post.createdAt)
							: edited
								? post.publishStatus === PostPublishStatus.DRAFT
									? t("whenEdited", { date: edited })
									: t("whenUpdated", { date: edited })
								: null}
					</span>
				)}
			</div>
		);
	};

	const stats = (post: PostListItem) =>
		[
			{ icon: "heart", label: t("likes"), value: post.likeCount },
			{ icon: "chat", label: t("commentsStat"), value: post.commentCount },
			{ icon: "share", label: t("shares"), value: post.shareCount },
			{ icon: "show", label: t("views"), value: post.viewCount },
		] as const;

	const engagement = (post: PostListItem) =>
		formatCount(
			Number(post.likeCount || 0) +
				Number(post.commentCount || 0) +
				Number(post.shareCount || 0),
		);

	const activePost =
		activePostId === null
			? (deepLinkPost ?? null)
			: (items.find((post) => String(post.id) === String(activePostId)) ??
				deepLinkPost ??
				null);

	const composeButton = canWrite ? (
		<Button href={composeHref} disabled={writeLocked}>
			{t("first")}
		</Button>
	) : null;
	const emptyState =
		filter === "all" ? (
			<>
				<SellerEmptyState variant="posts" seamless />
				{composeButton}
			</>
		) : (
			<p>{t("emptyFiltered")}</p>
		);

	return (
		<SellerPageShell
			className="seller-posts"
			title={t("title")}
			actions={
				canWrite ? (
					<Button href={composeHref} disabled={writeLocked}>
						<PlusIcon />
						<span>{t("compose")}</span>
					</Button>
				) : null
			}
		>
			{writeLocked && (
				<p className="seller-posts__notice" role="status">
					{t("suspendedNotice")}
				</p>
			)}
			{error && (
				<p className="seller-posts__error" role="alert">
					{error}
				</p>
			)}

			<fieldset
				className="seller-posts__filters"
				aria-label={t("filtersLabel")}
			>
				{FILTERS.map((tab) => (
					<Button
						key={tab.key}
						type="button"
						size="sm"
						variant={filter === tab.key ? "solid" : "bordered"}
						aria-pressed={filter === tab.key}
						onClick={() => setFilter(tab.key)}
					>
						{counts ? `${t(tab.label)} ${counts[tab.key]}` : t(tab.label)}
					</Button>
				))}
			</fieldset>

			<div className="seller-card seller-posts__card seller-mobile-disclosure-desktop">
				{loading && items.length === 0 ? (
					<SellerPostsSkeleton count={4} />
				) : items.length === 0 ? (
					<div className="seller-posts__empty">{emptyState}</div>
				) : (
					<ul className="seller-posts__list">
						{items.map((p) => (
							<li key={p.id} className="seller-posts__row">
								<button
									type="button"
									className="contents cursor-pointer border-0 bg-transparent p-0 text-left font-inherit text-inherit"
									onClick={() => setActivePostId(p.id)}
									aria-label={t("viewLabel", {
										excerpt: p.content?.slice(0, 30) || t("unnamed"),
									})}
								>
									<div className="seller-posts__cover">
										{showDesktopMedia && p.imageKeys[0] ? (
											<AppImage
												src={p.imageKeys[0]}
												preset={postCardPresetForMedia(p.imageKeys[0])}
												alt=""
												width={132}
												height={99}
												sizes="132px"
												loading="eager"
												className="size-full object-contain"
												fallbackLabel={t("imageFallback")}
											/>
										) : (
											<span className="seller-posts__cover-placeholder">
												<PostImageIcon />
											</span>
										)}
									</div>
									<div className="seller-posts__main">
										{statusBadge(p, "mb-1.5 flex items-center gap-2")}
										<p className="seller-posts__excerpt whitespace-pre-wrap">
											{p.content?.slice(0, 120) || t("noText")}
										</p>
										<div className="seller-posts__stats">
											{stats(p).map((stat) => (
												<PostStat
													key={stat.icon}
													icon={<AppIcon name={stat.icon} size={18} />}
													label={stat.label}
													value={stat.value}
												/>
											))}
										</div>
									</div>
								</button>
								<div className="seller-posts__actions">{rowActions(p)}</div>
							</li>
						))}
					</ul>
				)}
			</div>

			{loading && items.length === 0 ? (
				<SellerMobileDisclosureSkeleton count={4} />
			) : items.length === 0 ? (
				<div className="seller-mobile-disclosure-list">
					<div className="seller-card seller-posts__empty">{emptyState}</div>
				</div>
			) : (
				<SellerMobileDisclosureList
					items={items}
					getKey={postKey}
					ariaLabel={t("listLabel")}
					resetKey={`${sellerId ?? ""}:${filter}`}
					getSummary={(post) => ({
						label: t("summaryLabel", {
							excerpt: (postFirstLine(post) || t("noText")).slice(0, 30),
						}),
						leading: (
							<MobilePostThumbnail post={post} enabled={showMobileMedia} />
						),
						title: postFirstLine(post) || t("noText"),
						meta: t("interactions", { count: engagement(post) }),
						status: isPostHidden(post) ? (
							<PostHiddenBadge />
						) : (
							<PostPublishStatusBadge
								publishStatus={post.publishStatus}
								scheduledPublishAt={post.scheduledPublishAt}
								showPublished
							/>
						),
					})}
					deferDetailsUntilExpanded
					renderDetails={(post) => (
						<>
							<div className="seller-mobile-disclosure__body">
								{showMobileMedia && post.imageKeys[0] ? (
									<div className="relative aspect-[4/3] w-full overflow-hidden rounded-xl bg-content2">
										<AppImage
											src={post.imageKeys[0]}
											preset={postCardPresetForMedia(post.imageKeys[0])}
											alt=""
											fill
											sizes="(max-width: 767px) 100vw, 0px"
											loading="eager"
											className="size-full object-contain"
											fallbackLabel={t("imageFallback")}
										/>
									</div>
								) : null}

								{statusBadge(post, "flex min-w-0 items-center gap-2")}

								<p className="m-0 whitespace-pre-wrap text-sm font-semibold leading-6 text-foreground">
									{post.content?.slice(0, 240) || t("noText")}
								</p>

								<div className="seller-mobile-disclosure__detail-row">
									<span>{t("createdDate")}</span>
									<time>{formatTaipeiDate(post.createdAt) || "—"}</time>
								</div>

								<div className="seller-mobile-disclosure__facts">
									{stats(post).map((stat) => (
										<span
											key={stat.icon}
											className="seller-mobile-disclosure__fact inline-flex items-center gap-1.5"
										>
											<AppIcon name={stat.icon} size={16} />
											{stat.label} {formatCount(stat.value)}
										</span>
									))}
								</div>
							</div>

							<div className="seller-mobile-disclosure__actions">
								<Button
									type="button"
									variant="bordered"
									size="sm"
									onClick={() => setActivePostId(post.id)}
								>
									{t("view")}
								</Button>
								{rowActions(post)}
							</div>
						</>
					)}
				/>
			)}
			{query.hasNextPage ? (
				<div className="seller-orders__more">
					<Button
						variant="bordered"
						color="default"
						size="sm"
						onClick={() => void query.fetchNextPage()}
						disabled={query.isFetchingNextPage}
						isLoading={query.isFetchingNextPage}
						loadingLabel={t("loadingMore")}
					>
						{t("loadMore")}
					</Button>
				</div>
			) : null}
			{rescheduling?.scheduledPublishAt ? (
				<RescheduleDialog
					current={rescheduling.scheduledPublishAt}
					busy={commandMutation.isPending}
					onClose={() => setRescheduling(null)}
					onSubmit={(publishTime) =>
						commandMutation.mutate({
							kind: "reschedule",
							post: rescheduling,
							publishTime,
						})
					}
				/>
			) : null}
			<SellerPostDetailModal
				open={activePost !== null}
				post={activePost}
				allowBlockAuthor={scope.hasCapability("comments.block")}
				storePublic={
					capabilityStatus(seller, SellerCapability.PUBLIC_LISTING)?.active
				}
				onClose={() => {
					setActivePostId(null);
					setDeepLinkPost(null);
				}}
			/>
		</SellerPageShell>
	);
}
