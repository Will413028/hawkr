"use client";

import { useInfiniteQuery } from "@tanstack/react-query";
import { useState } from "react";
import HomeCompactNewArrivals from "@/features/home/components/HomeCompactNewArrivals";
import { listCollectionProducts } from "@/lib/catalog/public";
import {
	type HomeCollectionBlock,
	homeCollectionPageFingerprint,
	homeCollectionProducts,
	loadNextCollectionPage,
} from "@/lib/discovery/home-blocks";
import type { AppLocale } from "@/lib/intl/locales";
import { queryKeys } from "@/lib/query/keys";

export default function HomeCollectionSection({
	block,
	locale,
	seedFirstPage,
}: {
	block: HomeCollectionBlock;
	locale: AppLocale;
	seedFirstPage: boolean;
}) {
	const initialPage = {
		products: block.products,
		nextPageToken: block.nextPageToken,
	};
	const firstPageFingerprint = homeCollectionPageFingerprint(initialPage);
	const queryScope = `${locale}:${block.collectionId}:${firstPageFingerprint}`;
	const [loadMoreFor, setLoadMoreFor] = useState<string | null>(null);
	const loadMoreEnabled = seedFirstPage || loadMoreFor === queryScope;
	const query = useInfiniteQuery({
		queryKey: queryKeys.home.collection(
			locale,
			block.collectionId,
			firstPageFingerprint,
		),
		queryFn: ({ pageParam, signal }) =>
			loadNextCollectionPage(
				{
					collectionId: block.collectionId,
					nextPageToken: pageParam,
				},
				locale,
				listCollectionProducts,
				signal,
			),
		initialPageParam: seedFirstPage ? "" : block.nextPageToken,
		...(seedFirstPage
			? { initialData: { pages: [initialPage], pageParams: [""] } }
			: {}),
		getNextPageParam: (page) => page.nextPageToken || undefined,
		enabled: loadMoreEnabled,
		staleTime: Number.POSITIVE_INFINITY,
		gcTime: 30 * 60 * 1000,
	});

	const loadMore = () => {
		setLoadMoreFor(queryScope);
		void query.fetchNextPage().catch(() => undefined);
	};
	const queriedPages = query.data?.pages ?? [];
	const visiblePages = [{ products: block.products }, ...queriedPages];
	const hasMore = query.data ? query.hasNextPage : Boolean(block.nextPageToken);

	return (
		<HomeCompactNewArrivals
			products={homeCollectionProducts(visiblePages)}
			title={block.title}
			intro={block.intro}
			ariaLabel={block.title}
			hasMore={hasMore}
			loadingMore={query.isFetchingNextPage}
			loadMoreError={query.isFetchNextPageError}
			onRetryLoadMore={loadMore}
			onLoadMore={loadMore}
		/>
	);
}
