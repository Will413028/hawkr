import AppIcon from "@/components/shared/AppIcon";
import {
	FOOTER_COLUMN,
	FOOTER_HEADING,
	FOOTER_HEADING_DOT,
	FOOTER_LINK_LIST,
	FOOTER_SUMMARY,
	FOOTER_SUMMARY_CHEVRON,
	FOOTER_TEXT_LINK,
} from "@/components/shared/footerChrome";
import Link from "@/components/shared/Link";
import {
	getCachedCategoryTree,
	getCachedTrendingPostTags,
} from "@/lib/api/cached";

export const FOOTER_COLUMN_ITEM_CAP = 8;

interface FooterColumnLink {
	label: string;
	href: string;
}

export function footerCategoryHref(name: string): string {
	return `/market/products?category=${encodeURIComponent(name)}`;
}

export function footerHashtagHref(tag: string): string {
	return `/feed?hashtag=${encodeURIComponent(tag)}`;
}

const CATEGORY_FALLBACK: FooterColumnLink = {
	label: "全部商品",
	href: "/market/products",
};

const HASHTAG_FALLBACK: FooterColumnLink = {
	label: "看動態",
	href: "/feed",
};

function FooterDataColumn({
	heading,
	links,
	fallback,
}: {
	heading: string;
	links: FooterColumnLink[];
	fallback: FooterColumnLink;
}) {
	const items = links.length > 0 ? links : [fallback];
	return (
		<details className={FOOTER_COLUMN} open>
			<summary className={FOOTER_SUMMARY}>
				<h2 className={FOOTER_HEADING}>
					<span className={FOOTER_HEADING_DOT} />
					{heading}
				</h2>
				<AppIcon
					name="chevron-down"
					size={18}
					className={FOOTER_SUMMARY_CHEVRON}
				/>
			</summary>
			<ul className={FOOTER_LINK_LIST}>
				{items.map((link) => (
					<li key={link.href}>
						<Link href={link.href} className={FOOTER_TEXT_LINK}>
							{link.label}
						</Link>
					</li>
				))}
			</ul>
		</details>
	);
}

export default async function FooterCategoryColumns() {
	const [categoryTree, trendingTags] = await Promise.all([
		getCachedCategoryTree().catch(() => []),
		getCachedTrendingPostTags(FOOTER_COLUMN_ITEM_CAP).catch(() => []),
	]);

	const categoryLinks: FooterColumnLink[] = (
		Array.isArray(categoryTree) ? categoryTree : []
	)
		.flatMap((node) => {
			const name = String((node as { name?: unknown })?.name ?? "").trim();
			if (!name) return [];
			return [{ label: name, href: footerCategoryHref(name) }];
		})
		.slice(0, FOOTER_COLUMN_ITEM_CAP);

	const hashtagLinks: FooterColumnLink[] = (trendingTags ?? [])
		.flatMap((tag) => {
			if (!tag.name) return [];
			return [
				{
					label: tag.label || `#${tag.name}`,
					href: footerHashtagHref(tag.name),
				},
			];
		})
		.slice(0, FOOTER_COLUMN_ITEM_CAP);

	return (
		<>
			<FooterDataColumn
				heading="商品分類"
				links={categoryLinks}
				fallback={CATEGORY_FALLBACK}
			/>
			<FooterDataColumn
				heading="熱門話題"
				links={hashtagLinks}
				fallback={HASHTAG_FALLBACK}
			/>
		</>
	);
}
