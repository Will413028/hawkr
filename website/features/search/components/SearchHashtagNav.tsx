"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "@/components/shared/Link";
import {
	type HashtagStat,
	suggestHashtags,
	trendingHashtags,
} from "@/lib/catalog/public";
import { activeLocale } from "@/lib/intl/active-locale";
import { clampSearchQuery } from "@/lib/search/bff";

const MAX_HASHTAGS = 10;

export function searchHashtags(query: string): Promise<HashtagStat[]> {
	const keyword = clampSearchQuery(query.trim().replace(/^#+/, ""));
	return keyword
		? suggestHashtags(keyword, { contains: true, maxResults: MAX_HASHTAGS })
		: trendingHashtags(MAX_HASHTAGS);
}

export default function SearchHashtagNav({ query }: { query: string }) {
	const { data } = useQuery<HashtagStat[]>({
		queryKey: ["search", "hashtags", query, activeLocale()],
		queryFn: () => searchHashtags(query).catch(() => [] as HashtagStat[]),
		staleTime: 60_000,
		gcTime: 5 * 60 * 1000,
		placeholderData: (previous) => previous,
	});
	const hashtags = data ?? [];
	if (!hashtags.length) return null;
	return (
		<nav
			className="flex flex-wrap gap-2 mb-[18px]"
			aria-label={query ? "相關 hashtag" : "熱門 hashtag"}
		>
			{hashtags.map((tag) => (
				<Link
					href={`/search?q=${encodeURIComponent(tag.name)}`}
					key={tag.name}
					className="px-3.5 py-2 text-[0.8125rem] rounded-full bg-[var(--surface-card,rgba(255,255,255,0.7))] border border-[var(--border-soft,rgb(var(--color-ink-950-rgb)/0.1))] text-[var(--ink-body)] transition-all duration-[var(--hkui-dur-fast)] ease-[var(--hkui-ease)] hover:bg-hk-primary hover:border-hk-primary hover:text-hk-inverse dark:bg-white/6 dark:border-[rgba(245,222,165,0.18)] dark:text-[rgba(245,222,165,0.92)] dark:hover:bg-hk-primary dark:hover:border-hk-primary dark:hover:text-hk-inverse"
				>
					<span aria-hidden="true">#</span>
					{tag.display || tag.name}
				</Link>
			))}
		</nav>
	);
}
