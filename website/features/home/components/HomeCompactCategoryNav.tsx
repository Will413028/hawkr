"use client";

import * as React from "react";
import AppIcon, { type AppIconName } from "@/components/shared/AppIcon";
import Link from "@/components/shared/Link";
import { homeCategoryHref } from "@/lib/discovery/home-blocks";
import { useDragScroll } from "@/lib/hooks/useDragScroll";
import type { AppLocale } from "@/lib/intl/locales";
import type { CategoryNode } from "@/lib/market/listFilters";

type CompactCategoryItem = {
	label: string;
	href: string;
	separatorBefore?: boolean;

	icon?: AppIconName;

	frameClass?: string;

	categoryId?: string;
};

const compactCategories: CompactCategoryItem[] = [
	{
		label: "本週新品",
		href: "/market/products?sort=最新上架",
		icon: "sparkle",
		frameClass: "home-chip-frame--gold",
	},
	{
		label: "特惠商品",
		href: "/market/products",
		icon: "discount",
		frameClass: "home-chip-frame--primary",
	},
];

export default function HomeCompactCategoryNav({
	categories,
	locale,
}: {
	categories: CategoryNode[];
	locale: AppLocale;
}) {
	const railRef = React.useRef<HTMLDivElement>(null);
	useDragScroll(railRef);
	const items = [
		...compactCategories,
		...categories.flatMap((category, index) =>
			category.id && category.name
				? [
						{
							label: category.name,
							href: homeCategoryHref(String(category.id), locale),
							categoryId: String(category.id),
							...(index === 0 ? { separatorBefore: true } : {}),
						},
					]
				: [],
		),
	];

	return (
		<section
			aria-label="分類捷徑"
			className="home-fixed-section relative z-[2]"
		>
			<div
				ref={railRef}
				className="home-category-rail home-section-surface flex cursor-grab select-none items-center gap-1 overflow-x-auto rounded-[18px] border border-white/60 bg-hk-surface-card/80 p-3 shadow-hk-card backdrop-blur-md [overscroll-behavior-x:contain] [scrollbar-width:none] [&::-webkit-scrollbar]:hidden [&_img]:[-webkit-user-drag:none]"
			>
				{items.map((item) => (
					<CompactCategoryChip key={item.label} item={item} />
				))}
			</div>
		</section>
	);
}

const CHIP_CLASS =
	"home-chip group flex shrink-0 flex-col items-center gap-1 rounded-hk-lg px-3 py-1.5 text-inherit no-underline transition-[transform,background] duration-200 hover:-translate-y-0.5 hover:bg-hk-primary-subtle focus-visible:-translate-y-0.5 focus-visible:bg-hk-primary-subtle focus-visible:outline-none";

interface CompactCategoryChipProps {
	item: CompactCategoryItem;
}

function CompactCategoryChip({ item }: CompactCategoryChipProps) {
	const body = (
		<>
			<span className="home-chip-icon grid size-9 place-items-center overflow-hidden rounded-hk-lg text-sm font-black text-hk-primary">
				{item.categoryId ? (
					<AppIcon name="category" size={22} />
				) : item.icon ? (
					<span
						className={`home-chip-frame grid size-8 place-items-center rounded-full ${
							item.frameClass ?? ""
						}`}
					>
						<AppIcon name={item.icon} size={22} />
					</span>
				) : null}
			</span>
			<span className="whitespace-nowrap text-xs font-bold text-hk-heading">
				{item.label}
			</span>
		</>
	);

	return (
		<div className="flex shrink-0 items-center gap-1">
			{item.separatorBefore ? (
				<span className="mx-1 h-9 w-px bg-hk-home-ink/10" aria-hidden="true" />
			) : null}
			<Link
				href={item.href}
				className={CHIP_CLASS}
				data-seasonal-category={item.categoryId}
			>
				{body}
			</Link>
		</div>
	);
}
