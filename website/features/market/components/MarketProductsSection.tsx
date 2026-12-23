import { getCachedMarketFirstPage } from "@/lib/api/cached";
import type { ListTotal } from "@/lib/catalog/public";
import type { AppLocale } from "@/lib/intl/locales";
import { productCardToItem } from "@/lib/market/productItem";
import type { MarketProductItem } from "@/lib/market/types";

export const MARKET_INITIAL_PAGE_SIZE = 24;

export async function loadMarketLandingSection({
	pageSize,
	locale,
}: {
	pageSize: number;
	locale: AppLocale;
}): Promise<{
	products: MarketProductItem[];
	initialDone: boolean;
	nextPageToken: string;
	total?: ListTotal;
}> {
	const page = await getCachedMarketFirstPage(pageSize, locale).catch(
		() => null,
	);
	if (!page) return { products: [], initialDone: false, nextPageToken: "" };
	return {
		products: page.items.map(productCardToItem),
		initialDone: page.nextPageToken === "",
		nextPageToken: page.nextPageToken,
		total: { size: page.total, isLowerBound: page.totalIsLowerBound },
	};
}
