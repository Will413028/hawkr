import Link from "@/components/shared/Link";
import MarketProductCard from "@/features/market/components/MarketProductCard";
import type { ProductCard } from "@/lib/catalog/public";
import { productCardToItem } from "@/lib/market/productItem";

interface RecommendedProductRailProps {
	products: ProductCard[];
}

export default function RecommendedProductRail({
	products,
}: RecommendedProductRailProps) {
	if (!products.length) return null;
	return (
		<section className="flex flex-col gap-3.5" aria-label="推薦給你的商品">
			<header className="flex items-end justify-between gap-3">
				<div>
					<strong className="block text-lg text-[var(--ink-heading)] mb-0.5 dark:text-[#f5e9c3]">
						推薦給您
					</strong>
					<small className="text-[0.8125rem] text-[var(--ink-soft)]">
						本週精選
					</small>
				</div>
				<Link
					className="text-[0.8125rem] text-[var(--action-primary)] no-underline font-medium whitespace-nowrap hover:underline"
					href="/market/products"
				>
					看市集 →
				</Link>
			</header>
			<div className="grid grid-cols-[repeat(auto-fill,minmax(220px,1fr))] gap-5 max-[680px]:grid-cols-2 max-[680px]:gap-3">
				{products.map((product) => {
					const item = productCardToItem(product);
					return (
						<MarketProductCard
							key={`recommend-${item.id}`}
							product={item}
							imageLoading="lazy"
						/>
					);
				})}
			</div>
		</section>
	);
}
