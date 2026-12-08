"use client";

import { useQuery } from "@tanstack/react-query";
import * as React from "react";
import EmptyStatePanel from "@/components/shared/EmptyStatePanel";
import FeedStories, {
	type StoryTabKey,
} from "@/features/feed/components/FeedStories";
import InfiniteFeed from "@/features/feed/components/InfiniteFeed";
import type { StoryItem } from "@/features/feed/components/StoryRail";
import { useFeedUiStore } from "@/features/feed/feedUiStore";
import { recommendedStoriesFromStores } from "@/features/feed/recommendedStories";
import type { PostListItem } from "@/lib/api/openapi-types";
import { fetchRecommendedStores } from "@/lib/discovery/recommended";
import {
	type FeedListSnapshot,
	feedListSnapshotForInitialRender,
	peekFeedListSnapshot,
	takeFeedListSnapshot,
} from "@/lib/feed/listSnapshot";
import { useHydrationSafeClientRender } from "@/lib/hooks/useHydrationSafeClientRender";
import { queryKeys } from "@/lib/query/keys";

interface FeedClientShellProps {
	stories: StoryItem[];
	initialPosts: PostListItem[];
	initialPage?: number;
	initialNextPageToken?: string;
	pageSize: number;
	sellerId?: string;
	hashtag?: string;
	hasActiveFilter?: boolean;

	initialSeedFailed?: boolean;

	initialPostId?: string;

	deepLinkPost?: PostListItem | null;
}

export default function FeedClientShell({
	stories,
	initialPosts,
	initialPage,
	initialNextPageToken,
	pageSize,
	sellerId,
	hashtag,
	hasActiveFilter = false,
	initialSeedFailed = false,
	initialPostId,
	deepLinkPost,
}: FeedClientShellProps) {
	const hydrationSafeClientRender = useHydrationSafeClientRender();
	const [restoredSnapshot] = React.useState<FeedListSnapshot | null>(() =>
		feedListSnapshotForInitialRender(hydrationSafeClientRender, () =>
			peekFeedListSnapshot(window.location.pathname + window.location.search),
		),
	);
	React.useEffect(() => {
		takeFeedListSnapshot(window.location.pathname + window.location.search);
	}, []);
	const canEnrichStories =
		!sellerId && !hashtag && (!initialSeedFailed || Boolean(restoredSnapshot));
	const sellersQuery = useQuery({
		queryKey: queryKeys.feed.recommendedSellers(),
		queryFn: ({ signal }) => fetchRecommendedStores(24, { signal }),
		enabled: canEnrichStories,
		staleTime: 10 * 60 * 1000,
		gcTime: 30 * 60 * 1000,
		refetchOnMount: false,
	});
	const enrichedStories = React.useMemo(() => {
		const sellers = sellersQuery.data ?? [];
		return sellers.length > 0 ? recommendedStoriesFromStores(sellers) : stories;
	}, [sellersQuery.data, stories]);
	const feedScopeKey = `${sellerId ?? ""}:${hashtag ?? ""}`;
	const storeActiveTab = useFeedUiStore((state) =>
		state.activeTabScopeKey === feedScopeKey ? state.activeTab : "recommend",
	);
	const setActiveTab = useFeedUiStore((state) => state.setActiveTab);
	const setScopedActiveTab = React.useCallback(
		(nextTab: StoryTabKey) => setActiveTab(nextTab, feedScopeKey),
		[feedScopeKey, setActiveTab],
	);
	const [snapshotTabApplied, setSnapshotTabApplied] = React.useState(false);
	const activeTab = (
		!snapshotTabApplied && restoredSnapshot?.activeTab
			? restoredSnapshot.activeTab
			: storeActiveTab
	) as StoryTabKey;
	React.useEffect(() => {
		if (!restoredSnapshot?.activeTab || snapshotTabApplied) return;
		setActiveTab(restoredSnapshot.activeTab, feedScopeKey);
		setSnapshotTabApplied(true);
	}, [feedScopeKey, restoredSnapshot, setActiveTab, snapshotTabApplied]);
	const isFollowMode = activeTab === "follow";
	const showFeed =
		initialPosts.length > 0 || Boolean(restoredSnapshot) || initialSeedFailed;

	return (
		<>
			{enrichedStories.length > 0 ? (
				<FeedStories
					items={enrichedStories}
					activeTab={activeTab}
					onTabChange={setScopedActiveTab}
					reserveRegion={canEnrichStories}
				/>
			) : null}
			{showFeed ? (
				<InfiniteFeed
					progressiveImages
					initialPosts={initialPosts}
					initialPage={initialPage}
					initialNextPageToken={initialNextPageToken}
					pageSize={pageSize}
					sellerId={sellerId}
					hashtag={hashtag}
					initialSeedFailed={initialSeedFailed}
					hasActiveFilter={hasActiveFilter}
					filterMode={isFollowMode ? "followed" : "all"}
					activeTab={activeTab}
					initialPostId={initialPostId}
					deepLinkPost={deepLinkPost}
					restoredSnapshot={restoredSnapshot}
				/>
			) : (
				<EmptyStatePanel
					className="hkui-feed-end hkui-feed-end--empty"
					icon="document"
					title={hasActiveFilter ? "目前沒有符合條件的動態" : "目前沒有動態"}
					description={
						hasActiveFilter
							? "換個主題、商家或回到推薦動態再試一次。"
							: "新的店家故事準備好後會出現在這裡。"
					}
					iconSize={108}
				/>
			)}
		</>
	);
}
