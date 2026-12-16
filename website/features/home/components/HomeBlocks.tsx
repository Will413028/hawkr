import { Suspense } from "react";
import JsonLd from "@/components/seo/JsonLd";
import { HomeSkeleton } from "@/components/shared/RouteLoadingVariants";
import HomeCollectionSection from "@/features/home/components/HomeCollectionSection";
import HomePostsSection from "@/features/home/components/HomePostsSection";
import HomeSectionErrorBoundary from "@/features/home/components/HomeSectionErrorBoundary";
import HomeSellersSection from "@/features/home/components/HomeSellersSection";
import { readHomeBlocks } from "@/lib/api/home-bootstrap.server";
import {
	buildHomeBlocks,
	homeItemListProductIds,
} from "@/lib/discovery/home-blocks";
import type { AppLocale } from "@/lib/intl/locales";
import { itemListSchema } from "@/lib/seo/jsonld";
import { productUrl } from "@/lib/seo/urls";

export default async function HomeBlocks({ locale }: { locale: AppLocale }) {
	const response = await readHomeBlocks(locale);
	const blocks = buildHomeBlocks(response.blocks);
	const productUrls = homeItemListProductIds(blocks).map((id) =>
		productUrl(id, locale),
	);

	return (
		<>
			{productUrls.length > 0 && <JsonLd data={itemListSchema(productUrls)} />}
			<span data-hk-initial-content-ready="home" hidden />
			{blocks.map((block) => {
				const key =
					block.kind === "COLLECTION"
						? `${block.position}:${block.collectionId}`
						: `${block.position}:${block.kind}`;
				const content =
					block.kind === "COLLECTION" ? (
						<HomeCollectionSection
							block={block}
							locale={locale}
							seedFirstPage={!response.partial}
						/>
					) : block.kind === "RECOMMENDED_SELLERS" ? (
						<HomeSellersSection block={block} locale={locale} />
					) : (
						<HomePostsSection block={block} locale={locale} />
					);
				return (
					<HomeSectionErrorBoundary key={key}>
						<Suspense fallback={<HomeSkeleton />}>{content}</Suspense>
					</HomeSectionErrorBoundary>
				);
			})}
		</>
	);
}
