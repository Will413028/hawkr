import "@/styles/features/market.css";
import "@/styles/features/market-products-list.css";
import "@/styles/features/feed-components.css";
import "@/styles/features/search-agent-entry.css";
import { getCachedHotProducts, getCachedPublicPosts } from "@/lib/api/cached";
import type { AppLocale } from "@/lib/intl/locales";
import RecommendedPostRail from "./components/RecommendedPostRail";
import RecommendedProductRail from "./components/RecommendedProductRail";
import SearchClient from "./SearchClient";

export default async function SearchPage({ locale }: { locale: AppLocale }) {
	const [hotProducts, landingPosts] = await Promise.all([
		getCachedHotProducts(8, locale).catch(() => []),
		getCachedPublicPosts(8).catch(() => ({
			pageSize: 8,
			nextPageToken: "",
			records: [],
		})),
	]);

	const landing = (
		<section
			className="w-[min(1440px,calc(100%-48px))] mx-auto max-md:w-[min(100%-28px,680px)] flex flex-col gap-10 pt-2"
			aria-label="探索內容"
		>
			<RecommendedProductRail products={hotProducts} />
			<RecommendedPostRail posts={landingPosts.records ?? []} />
		</section>
	);

	return <SearchClient landing={landing} />;
}
