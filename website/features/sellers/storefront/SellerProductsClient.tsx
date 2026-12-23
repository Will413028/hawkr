"use client";

import { useTranslations } from "next-intl";
import * as React from "react";
import Button from "@/components/ui/Button";
import StorefrontProductGrid from "@/features/sellers/storefront/StorefrontProductGrid";
import { type ProductCardPage, searchProducts } from "@/lib/catalog/public";
import { useLoadMoreList } from "@/lib/hooks/useLoadMoreList";
import { productCardToItem } from "@/lib/market/productItem";

const PAGE_SIZE = 12;

interface SellerProductsClientProps {
	sellerId: string;
	initial: ProductCardPage;
	unavailable: boolean;
}

export default function SellerProductsClient({
	sellerId,
	initial,
	unavailable,
}: SellerProductsClientProps) {
	const t = useTranslations("seller.storefront");
	const fetchPage = React.useCallback(
		(pageToken: string, signal: AbortSignal) =>
			searchProducts(
				{ filter: { storeIds: [sellerId] }, pageSize: PAGE_SIZE, pageToken },
				{ signal },
			),
		[sellerId],
	);
	const { items, hasMore, loading, error, restored, loadMore, restart } =
		useLoadMoreList({ initial, fetchPage });
	const cards = React.useMemo(() => items.map(productCardToItem), [items]);
	const alert =
		unavailable || error ? (
			<p role="alert" className="mt-4 text-center text-hk-muted">
				{t("unavailable")}
			</p>
		) : null;

	return (
		<>
			<span data-hk-page-content-ready="seller-storefront" hidden />
			{restored ? (
				<div className="flex justify-center mb-4">
					<Button variant="bordered" onClick={restart}>
						{t("fromStart")}
					</Button>
				</div>
			) : null}
			{unavailable && cards.length === 0 ? (
				alert
			) : (
				<StorefrontProductGrid
					items={cards}
					footer={
						<>
							{alert}
							{hasMore ? (
								<div className="flex justify-center mt-6">
									<Button
										variant="bordered"
										isLoading={loading}
										loadingLabel={t("loadingMore")}
										onClick={() => void loadMore()}
									>
										{t("loadMore")}
									</Button>
								</div>
							) : null}
						</>
					}
				/>
			)}
		</>
	);
}
