"use client";

import { useQuery } from "@tanstack/react-query";
import AppIcon from "@/components/shared/AppIcon";
import FeedClientShell from "@/features/feed/components/FeedClientShell";
import type { StoryItem } from "@/features/feed/components/StoryRail";
import type { PostDetail, PostListItem } from "@/lib/api/openapi-types";
import { feedScopeOf } from "@/lib/feed/scope";
import { useUrlSearchParams } from "@/lib/hooks/useUrlSearchParams";
import {
	FALLBACK_POST_IMAGE,
	fetchPostDetailForViewer,
} from "@/lib/posts/repo";

const TOPIC_LABELS: Record<string, string> = {
	following: "追蹤店家",
	story: "店家故事",
	new: "新品上架",
	deal: "優惠活動",
};

function postDetailToListItem(detail: PostDetail): PostListItem {
	return {
		id: detail.id,
		sellerId: detail.sellerId,
		storeCode: "",
		sellerName: detail.sellerName?.trim() || "Hawkr 選品",
		logoKey: detail.logoKey?.trim() ?? "",
		content: detail.content ?? "",
		imageKeys: detail.imageKeys?.[0]?.trim()
			? [detail.imageKeys[0].trim()]
			: [FALLBACK_POST_IMAGE],
		product: detail.products?.[0]
			? {
					...detail.products[0],
					imageKey: detail.products[0].imageKey?.trim() || FALLBACK_POST_IMAGE,
					name: detail.products[0].name?.trim() || "商品",
					price: detail.products[0].price?.trim() || "",
				}
			: null,
		commentCount: detail.commentCount,
		likeCount: detail.likeCount,
		shareCount: detail.shareCount,
		viewCount: detail.viewCount,
		isLiked: detail.isLiked,
		createdAt: detail.createdAt,
		tags: detail.tags ?? [],
	};
}

interface FeedParamControllerProps {
	initialPosts: PostListItem[];

	initialNextPageToken: string;
	stories: StoryItem[];
	pageSize: number;

	initialSeedFailed: boolean;
}

export default function FeedParamController({
	initialPosts,
	initialNextPageToken,
	stories,
	pageSize,
	initialSeedFailed,
}: FeedParamControllerProps) {
	const params = useUrlSearchParams();
	const { sellerId, topic, hashtag, postId } = feedScopeOf(params);
	const topicLabel = topic ? TOPIC_LABELS[topic] : undefined;

	const deepLinkQuery = useQuery<PostListItem | null>({
		queryKey: ["feed", "deep-link-post", postId],
		queryFn: async () => {
			try {
				return postDetailToListItem(await fetchPostDetailForViewer(postId));
			} catch {
				return null;
			}
		},
		enabled: Boolean(postId),
		staleTime: 60_000,
		gcTime: 5 * 60 * 1000,
	});

	return (
		<>
			{topicLabel && (
				<div
					className="flex items-center gap-2.5 py-3 px-4 mb-3 rounded-[14px] bg-[rgb(var(--color-brand-primary-strong-rgb)/0.08)] border border-[rgb(var(--color-brand-primary-strong-rgb)/0.22)] text-[length:var(--text-sm)] text-[color:var(--hkui-foreground)] flex-wrap"
					role="status"
				>
					<AppIcon
						name="pin"
						size={16}
						className="text-[color:var(--hkui-primary)]"
					/>
					<strong className="font-semibold text-[color:var(--hkui-primary)]">
						主題：{topicLabel}
					</strong>
					<small className="text-[color:var(--hkui-foreground-soft)] text-[length:var(--text-xs)]">
						已套用主題篩選 — 點選導覽列「推薦動態」可清除
					</small>
				</div>
			)}
			<FeedClientShell
				stories={stories}
				initialPosts={initialPosts}
				initialPage={1}
				initialNextPageToken={initialNextPageToken}
				pageSize={pageSize}
				sellerId={sellerId || undefined}
				hashtag={hashtag || undefined}
				hasActiveFilter={Boolean(sellerId || topic || hashtag)}
				initialSeedFailed={initialSeedFailed}
				initialPostId={postId || undefined}
				deepLinkPost={deepLinkQuery.data ?? undefined}
			/>
		</>
	);
}
