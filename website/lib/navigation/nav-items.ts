export interface NavMegaLink {
	label: string;
	href: string;
	desc?: string;
	badge?: string;
}

export interface NavMegaColumn {
	title: string;
	links: NavMegaLink[];

	source?: "categories" | "hashtags";
}

export interface NavMegaFeature {
	eyebrow?: string;
	title: string;
	desc: string;
	href: string;
	cta: string;
	image?: string;
}

export interface NavItem {
	label: string;
	href: string;
	panel?: {
		columns: NavMegaColumn[];
		feature?: NavMegaFeature;

		banners?: boolean;

		weeklyPost?: boolean;
	};
}

export type NavLabelKey =
	| "feed"
	| "market"
	| "search"
	| "categories"
	| "trendingHashtags";

export function buildNavItems(t: (key: NavLabelKey) => string): NavItem[] {
	return [
		{
			label: t("feed"),
			href: "/feed",
			panel: {
				columns: [{ title: t("trendingHashtags"), links: [] }],
				weeklyPost: true,
			},
		},
		{
			label: t("market"),
			href: "/market/products",
			panel: {
				columns: [
					{ title: t("categories"), links: [], source: "categories" },
					{ title: t("trendingHashtags"), links: [], source: "hashtags" },
				],
				banners: true,
			},
		},
		{ label: t("search"), href: "/search" },
	];
}
