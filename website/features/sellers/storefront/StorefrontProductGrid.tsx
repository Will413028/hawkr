"use client";

import MasonryGrid, {
	type MasonryBreakpoint,
} from "@/components/shared/MasonryGrid";
import Pagination from "@/components/shared/Pagination";
import MarketProductCard from "@/features/market/components/MarketProductCard";
import type { MarketProductItem } from "@/lib/market/types";

const SELLER_PRODUCT_GRID_BREAKPOINTS: MasonryBreakpoint[] = [
	{ maxWidth: 360, track: "repeat(2, minmax(0, 1fr))", gap: 12 },
	{ maxWidth: 680, track: "repeat(2, minmax(0, 1fr))", gap: 12 },
	{ maxWidth: 840, track: "repeat(2, minmax(0, 1fr))", gap: 12 },
	{ maxWidth: 1120, track: "repeat(3, minmax(0, 1fr))", gap: 16 },
	{
		maxWidth: Number.POSITIVE_INFINITY,
		track: "repeat(auto-fill, minmax(280px, 1fr))",
		gap: 18,
	},
];

interface StorefrontProductGridProps {
	items: MarketProductItem[];
	currentPage: number;
	totalPages: number;
	onPageChange: (page: number) => void;

	cardPreview?: boolean;

	paginationWrapper?: (pagination: React.ReactNode) => React.ReactNode;
}

export default function StorefrontProductGrid({
	items,
	currentPage,
	totalPages,
	onPageChange,
	cardPreview = false,
	paginationWrapper,
}: StorefrontProductGridProps) {
	const pagination = (
		<Pagination
			current={currentPage}
			total={totalPages}
			onPageChange={onPageChange}
		/>
	);
	return (
		<>
			{items.length > 0 ? (
				<MasonryGrid
					breakpoints={SELLER_PRODUCT_GRID_BREAKPOINTS}
					className="market-product-grid"
					getKey={(product) => product.id}
					items={items}
					renderItem={(product, index) => (
						<MarketProductCard
							index={index}
							priority={index === 0}
							imageLoading="eager"
							product={product}
							previewMode={cardPreview}
							storefrontPreviewMode={cardPreview}
						/>
					)}
				/>
			) : (
				<div
					className="glass-card glass-card--lg"
					style={{
						marginTop: 24,
						textAlign: "center",
						color: "var(--ink-body)",
					}}
				>
					<p>此賣家目前沒有商品</p>
				</div>
			)}

			{paginationWrapper ? paginationWrapper(pagination) : pagination}
		</>
	);
}
