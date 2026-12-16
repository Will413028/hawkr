import type { Metadata } from "next";
import "@/styles/features/cart.css";
import "@/styles/features/market.css";
import "@/styles/features/cart-recommendations.css";
import CartClient from "@/features/cart/CartClient";
import MarketProductCard from "@/features/market/components/MarketProductCard";
import { getCachedHotProducts } from "@/lib/api/cached";
import { productCardToItem } from "@/lib/market/productItem";
import { localeFromParam } from "@/lib/seo/metadata";

export const metadata: Metadata = {
	title: "購物車",
	description:
		"檢視已加入購物車的商品、調整數量、套用優惠碼，並選擇配送方式準備結帳。",
};

export default async function CartPage({
	params,
}: {
	params: Promise<{ locale: string }>;
}) {
	const { locale } = await params;
	const hotProducts = await getCachedHotProducts(
		6,
		localeFromParam(locale),
	).catch(() => []);
	const cards = hotProducts.map(productCardToItem);

	return (
		<div className="cart-shell-page relative isolate overflow-hidden bg-transparent pt-[var(--page-start-gap,6px)] text-hk-body max-md:px-0 max-md:py-[52px] max-md:pt-[var(--page-start-gap,var(--hkui-space-4))]">
			<div className="w-[min(1440px,calc(100%-48px))] mx-auto max-md:w-[min(100%-28px,680px)]">
				<CartClient />

				{cards.length > 0 ? (
					<>
						<section
							className="max-w-[760px] mx-auto mb-8 text-center"
							style={{ marginTop: 48 }}
						>
							<span className="inline-flex w-fit mb-3.5 text-hk-primary cart-type-support tracking-normal uppercase">
								Keep shopping
							</span>
							<h2 className="m-0 mb-3.5 text-hk-heading cart-type-section-title">
								挑完購物車，再看看熱銷商品
							</h2>
						</section>
						<section
							aria-label="購物車商品推薦"
							className="cart-recommendations grid grid-cols-[repeat(auto-fill,minmax(220px,1fr))] gap-5 max-[680px]:grid-cols-2 max-[680px]:gap-3"
						>
							{cards.map((card, index) => (
								<MarketProductCard
									key={card.id}
									product={card}
									index={index}
									listContext={{
										listId: "cart_keep_shopping",
										listName: "購物車為你推薦",
									}}
								/>
							))}
						</section>
					</>
				) : null}
			</div>
		</div>
	);
}
