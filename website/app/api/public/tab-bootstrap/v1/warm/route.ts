import { MARKET_INITIAL_PAGE_SIZE } from "@/features/market/components/MarketProductsSection";
import {
	getCachedCategoryTree,
	getCachedHotProducts,
	getCachedMarketFirstPage,
	getCachedPopularHashtags,
	getCachedRecommendedSellers,
} from "@/lib/api/cached";
import { requestLocale } from "@/lib/intl/request-locale";

type WarmableTab = "feed" | "market" | "search";

function isWarmableTab(value: string | null): value is WarmableTab {
	return value === "feed" || value === "market" || value === "search";
}

export async function GET(request: Request) {
	const params = new URL(request.url).searchParams;
	const tab = params.get("tab");
	const locale = requestLocale(params);
	if (!isWarmableTab(tab)) {
		return Response.json(
			{ code: 400, message: "invalid tab" },
			{
				status: 400,
				headers: { "cache-control": "private, no-store" },
			},
		);
	}

	if (tab === "feed") {
	} else if (tab === "market") {
		await Promise.all([
			getCachedMarketFirstPage(MARKET_INITIAL_PAGE_SIZE, locale).catch(
				() => null,
			),
			getCachedCategoryTree(locale).catch(() => null),
			getCachedPopularHashtags(8, locale).catch(() => null),
			getCachedRecommendedSellers(12).catch(() => null),
		]);
	} else {
		await getCachedHotProducts(8, locale).catch(() => null);
	}

	return new Response(null, {
		status: 204,
		headers: {
			"cache-control": "private, no-store",
			"x-content-type-options": "nosniff",
		},
	});
}
