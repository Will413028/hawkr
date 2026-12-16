import { connection } from "next/server";
import HomeCompactMerchants from "@/features/home/components/HomeCompactMerchants";
import { getCachedRecommendedSellers } from "@/lib/api/cached";
import { HOME_SECTION_TIMEOUT_MS } from "@/lib/api/home-bootstrap.server";
import {
	type HomeRecommendedSellersBlock,
	loadHomeSectionOrHide,
	toHomeMerchantItem,
} from "@/lib/discovery/home-blocks";
import type { AppLocale } from "@/lib/intl/locales";

export default async function HomeSellersSection({
	block,
	locale,
}: {
	block: HomeRecommendedSellersBlock;
	locale: AppLocale;
}) {
	await connection();
	const sellers = await loadHomeSectionOrHide(() =>
		getCachedRecommendedSellers(24, locale, HOME_SECTION_TIMEOUT_MS),
	);
	if (!sellers) return null;
	return (
		<HomeCompactMerchants
			sellers={sellers.slice(0, 8).map(toHomeMerchantItem)}
			title={block.title}
			intro={block.intro}
		/>
	);
}
