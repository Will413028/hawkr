import type { HashtagStat } from "@/lib/catalog/public";

export const POPULAR_HASHTAG_LIMIT = 12;

export interface PopularSearchItem {
	name: string;
	href: string;
	source: "popular-hashtag";
}

function cleanName(value: string) {
	return value.trim().replace(/^#+/, "");
}

export function buildPopularSearchItems(
	popularHashtags?: HashtagStat[] | null,
): PopularSearchItem[] {
	const seen = new Set<string>();
	const liveItems = (popularHashtags ?? []).flatMap((tag) => {
		const name = cleanName(tag.name);
		const key = name.toLocaleLowerCase("zh-TW");
		if (!name || seen.has(key)) return [];
		seen.add(key);
		return {
			name,
			href: `/market/products?hashtags=${encodeURIComponent(name)}`,
			source: "popular-hashtag" as const,
		};
	});

	return liveItems.slice(0, POPULAR_HASHTAG_LIMIT);
}

export function buildPopularSearchPlaceholder(
	items: PopularSearchItem[],
	fallback: string,
) {
	const examples = items.slice(0, 3).map((item) => item.name);
	return examples.length > 0 ? `搜尋${examples.join("、")}...` : fallback;
}
