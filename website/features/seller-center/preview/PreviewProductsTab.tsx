"use client";

import { useTranslations } from "next-intl";
import * as React from "react";
import Button from "@/components/ui/Button";
import StorefrontProductGrid from "@/features/sellers/storefront/StorefrontProductGrid";
import { useMyProducts } from "@/lib/hooks/useSellerProducts";
import {
	PREVIEW_PRODUCT_FILTER,
	previewProductItem,
} from "@/lib/seller/storefront-preview";
import PreviewReadingControl from "./PreviewReadingControl";
import { usePreviewStore } from "./PreviewStoreContext";

export const PREVIEW_PRODUCTS_PAGE_SIZE = 12;

export default function PreviewProductsTab() {
	const t = useTranslations("seller.storefront");
	const { view } = usePreviewStore();
	const { products, loading, loadingMore, hasMore, error, loadMore } =
		useMyProducts(PREVIEW_PRODUCT_FILTER, {
			pageSize: PREVIEW_PRODUCTS_PAGE_SIZE,
		});
	const items = React.useMemo(
		() => products.map((product) => previewProductItem(product, view)),
		[products, view],
	);

	if (loading) {
		return (
			<p role="status" aria-busy="true">
				正在載入商品…
			</p>
		);
	}

	if (error && products.length === 0) {
		return (
			<p role="alert" className="mt-4 text-center text-hk-muted">
				{t("unavailable")}
			</p>
		);
	}

	return (
		<>
			<span data-hk-page-content-ready="seller-storefront" hidden />
			<StorefrontProductGrid
				items={items}
				cardPreview
				footer={
					<>
						{error ? (
							<p role="alert" className="mt-4 text-center text-hk-muted">
								{t("unavailable")}
							</p>
						) : null}
						{hasMore ? (
							<PreviewReadingControl>
								<div className="flex justify-center mt-6">
									<Button
										variant="bordered"
										isLoading={loadingMore}
										loadingLabel={t("loadingMore")}
										onClick={() => void loadMore()}
									>
										{t("loadMore")}
									</Button>
								</div>
							</PreviewReadingControl>
						) : null}
					</>
				}
			/>
		</>
	);
}
