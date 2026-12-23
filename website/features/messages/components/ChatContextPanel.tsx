"use client";

import * as React from "react";
import AppImage from "@/components/shared/AppImage";
import Link from "@/components/shared/Link";
import ChatPeerAvatar from "@/features/messages/components/ChatPeerAvatar";
import { type ProductCard, searchProducts } from "@/lib/catalog/public";
import { formatPriceRange } from "@/lib/products/pricing";
import { useStoreCardViews } from "@/lib/seller/useStoreCardViews";

export default function ChatContextPanel({ sellerId }: { sellerId: string }) {
	const { views } = useStoreCardViews(sellerId ? [sellerId] : []);
	const seller = views.get(String(sellerId));
	const [products, setProducts] = React.useState<ProductCard[]>([]);

	React.useEffect(() => {
		setProducts([]);
		if (!sellerId) return;
		const controller = new AbortController();
		searchProducts(
			{ filter: { storeIds: [sellerId] }, pageSize: 3 },
			{ signal: controller.signal },
		)
			.then((page) => setProducts(page.items))
			.catch(() => {});
		return () => controller.abort();
	}, [sellerId]);

	if (!seller) return null;

	return (
		<aside className="chat-context" aria-label="賣家資訊">
			<div className="chat-context__seller">
				<ChatPeerAvatar
					src={seller.logoUrl}
					alt={seller.name}
					className="chat-context__avatar"
					fallback="empty"
				/>
				<strong className="chat-context__name">{seller.name}</strong>
				{seller.href ? (
					<Link
						href={seller.href}
						data-hkui-button=""
						className="chat-context__cta"
					>
						前往賣場
					</Link>
				) : seller.labelText ? (
					<span className="chat-context__label">{seller.labelText}</span>
				) : null}
			</div>
			{products.length > 0 ? (
				<section className="chat-context__section" aria-label="店內商品">
					<h3>店內商品</h3>
					<ul className="chat-context__products">
						{products.map((p) => (
							<li key={p.id}>
								<Link
									href={`/products/${encodeURIComponent(p.id)}`}
									className="chat-context__product"
								>
									<AppImage
										src={p.coverUrl}
										alt=""
										width={52}
										height={52}
										sizes="52px"
										loading="lazy"
										className="chat-context__thumb"
									/>
									<span className="chat-context__product-meta">
										<span className="chat-context__product-name">
											{p.title}
										</span>
										<span className="chat-context__product-price">
											{formatPriceRange(
												p.minPrice,
												p.maxPrice > p.minPrice ? p.maxPrice : undefined,
											)}
										</span>
									</span>
								</Link>
							</li>
						))}
					</ul>
				</section>
			) : null}
		</aside>
	);
}
