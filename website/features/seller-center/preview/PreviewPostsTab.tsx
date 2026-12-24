"use client";

import { useInfiniteQuery } from "@tanstack/react-query";
import { useTranslations } from "next-intl";
import * as React from "react";
import Button from "@/components/ui/Button";
import PostCardV2 from "@/features/feed/components/PostCardV2";
import PostDetailViewer, {
	type OpenOriginRect,
} from "@/features/feed/components/PostDetailViewer";
import type { PostListItem } from "@/lib/api/openapi-types";
import { fetchPreviewPosts } from "@/lib/seller/preview-posts";
import { useSellerDataScope } from "@/lib/seller-data/scope";
import { usePreviewStore } from "./PreviewStoreContext";

function PostsEmpty() {
	const storefrontText = useTranslations("content.storefront");
	return (
		<div className="seller-posts-empty">
			<h2>還沒有貼文</h2>
			<p>{storefrontText("storePostsEmpty")}</p>
		</div>
	);
}

export function PreviewPostsGrid({
	posts,
	hasMore,
	loadingMore,
	onLoadMore,
}: {
	posts: PostListItem[];
	hasMore: boolean;
	loadingMore: boolean;
	onLoadMore: () => void;
}) {
	const [openId, setOpenId] = React.useState<string | null>(null);
	const [origin, setOrigin] = React.useState<OpenOriginRect | null>(null);
	const openIndex = openId
		? posts.findIndex((post) => String(post.id) === openId)
		: -1;

	return (
		<section
			className="seller-posts-board"
			data-hk-page-content-ready="seller-storefront"
		>
			{posts.length === 0 ? (
				<PostsEmpty />
			) : (
				<div className="hkui-feed-grid">
					{posts.map((post, index) => (
						<PostCardV2
							key={post.id}
							post={post}
							imageLoading="eager"
							imagePriority={index === 0}
							readOnly
							onOpen={(opened, rect) => {
								setOpenId(String(opened.id));
								setOrigin(
									rect
										? {
												top: rect.top,
												left: rect.left,
												width: rect.width,
												height: rect.height,
											}
										: null,
								);
							}}
						/>
					))}
				</div>
			)}
			{hasMore ? (
				<div
					className="hkui-feed-sentinel"
					data-storefront-preview-reading-control="true"
				>
					<Button
						variant="bordered"
						color="primary"
						radius="full"
						isLoading={loadingMore}
						loadingLabel="載入動態中…"
						onClick={onLoadMore}
					>
						載入更多動態
					</Button>
				</div>
			) : null}
			<PostDetailViewer
				readOnly
				posts={posts}
				initialIndex={openIndex >= 0 ? openIndex : null}
				onClose={() => {
					setOpenId(null);
					setOrigin(null);
				}}
				hasMore={false}
				openRect={origin}
			/>
		</section>
	);
}

export default function PreviewPostsTab() {
	const tError = useTranslations("errors.storefront");
	const { view } = usePreviewStore();
	const scope = useSellerDataScope();
	const query = useInfiniteQuery({
		queryKey: scope.keys.posts(view.storeId, { preview: "published" }),
		queryFn: ({ pageParam }) => fetchPreviewPosts(pageParam),
		initialPageParam: "",
		getNextPageParam: (last) => last.nextPageToken || undefined,
		staleTime: 30_000,
	});
	const posts = React.useMemo(
		() => query.data?.pages.flatMap((page) => page.items) ?? [],
		[query.data],
	);

	if (!query.data) {
		return query.isError ? (
			<p className="seller-profile__error" role="alert">
				{tError("postsUnavailable")}
			</p>
		) : (
			<p role="status" aria-busy="true">
				正在載入貼文…
			</p>
		);
	}
	return (
		<PreviewPostsGrid
			posts={posts}
			hasMore={query.hasNextPage}
			loadingMore={query.isFetchingNextPage}
			onLoadMore={() => void query.fetchNextPage()}
		/>
	);
}
