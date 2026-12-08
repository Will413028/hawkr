import {
	getCachedCategoryTree,
	getCachedHotProducts,
	getCachedPopularHashtags,
	getCachedProductsFirstPage,
	getCachedRecommendedSellers,
} from "@/lib/api/cached";
import { defaultLocale } from "@/lib/intl/locales";

type WarmableTab = "feed" | "market" | "search";

function isWarmableTab(value: string | null): value is WarmableTab {
	return value === "feed" || value === "market" || value === "search";
}

export async function GET(request: Request) {
	const tab = new URL(request.url).searchParams.get("tab");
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
			getCachedProductsFirstPage(100).catch(() => null),
			getCachedCategoryTree(defaultLocale).catch(() => null),
			getCachedPopularHashtags(8).catch(() => null),
			getCachedRecommendedSellers(12).catch(() => null),
		]);
	} else {
		await getCachedHotProducts(8, defaultLocale).catch(() => null);
	}

	return new Response(null, {
		status: 204,
		headers: {
			"cache-control": "private, no-store",
			"x-content-type-options": "nosniff",
		},
	});
}
