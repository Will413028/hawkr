import { connection } from "next/server";
import HomeCompactCategoryNav from "@/features/home/components/HomeCompactCategoryNav";
import { getCachedCategoryTree } from "@/lib/api/cached";
import { HOME_SECTION_TIMEOUT_MS } from "@/lib/api/home-bootstrap.server";
import { loadHomeSectionOrHide } from "@/lib/discovery/home-blocks";
import type { AppLocale } from "@/lib/intl/locales";

export default async function HomeCategorySection({
	locale,
}: {
	locale: AppLocale;
}) {
	await connection();
	const categories = await loadHomeSectionOrHide(() =>
		getCachedCategoryTree(locale, HOME_SECTION_TIMEOUT_MS),
	);
	if (!categories) return null;
	return <HomeCompactCategoryNav categories={categories} locale={locale} />;
}
