"use client";

import { Code, ConnectError } from "@connectrpc/connect";
import type { SellerProduct } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { useQuery } from "@tanstack/react-query";
import { useTranslations } from "next-intl";
import * as React from "react";
import { Drawer } from "@/components/shared/Drawer";
import Button from "@/components/ui/Button";
import { DrawerSkeleton } from "@/components/ui/DrawerSkeleton";
import ProductSellerIntro from "@/features/product/components/ProductSellerIntro";
import { mapLiveReviews } from "@/features/product/deriveDetailLayoutProps";
import ProductDetailLayout from "@/features/product/ProductDetailLayout";
import { listCategories } from "@/lib/catalog/public";
import { queryKeys } from "@/lib/query/keys";
import {
	fetchProductReviewStats,
	fetchProductReviewsPage,
	type Review,
} from "@/lib/reviews/repo";
import type { PublicStoreView } from "@/lib/seller/public-store";
import {
	previewSellerRecord,
	previewStoreStats,
	sellerProductPreviewView,
} from "@/lib/seller/storefront-preview";
import { useProductRepo } from "@/lib/seller-data/scope";

interface StorefrontProductPreviewDrawerProps {
	productId: string | null;
	productName?: string;
	store: PublicStoreView;
	onClose: () => void;
}

type ProductReviewsResult = { reviews: Review[]; total: number } | null;

interface LoadedProductPreview {
	detail: SellerProduct;
	reviewsResult: ProductReviewsResult;
}

interface ProductPreviewView {
	product: SellerProduct;
	store: PublicStoreView;
	categories: Awaited<ReturnType<typeof listCategories>>;
	reviewsResult: ProductReviewsResult;
}

type PreviewLoadState =
	| { status: "idle" | "loading" }
	| { status: "ready"; data: LoadedProductPreview }
	| { status: "unavailable" }
	| { status: "error" };

function ProductPreviewDetail({ data }: { data: ProductPreviewView }) {
	const { sellerStats, followerStats } = previewStoreStats(data.store);
	const seller = previewSellerRecord(data.store);
	const view = sellerProductPreviewView(data.product, data.categories, {
		id: data.store.storeId,
		storeCode: data.store.storeCode,
		name: data.store.name,
		location: `${data.store.city}${data.store.district}`,
	});
	const { reviews } = mapLiveReviews(data.reviewsResult);

	return (
		<div
			className="storefront-product-preview-drawer__content"
			data-storefront-product-preview-ready={data.product.id}
			onClickCapture={(event) => {
				const target = event.target;
				if (!(target instanceof Element) || !target.closest("a[href]")) return;
				event.preventDefault();
				event.stopPropagation();
			}}
			onSubmitCapture={(event) => {
				event.preventDefault();
				event.stopPropagation();
			}}
		>
			<ProductDetailLayout
				previewMode
				productId={data.product.id}
				view={view}
				seller={seller}
				sellerStats={sellerStats}
				reviews={reviews}
				reviewTotal={data.product.reviewCount}
				sellerIntroSlot={
					<ProductSellerIntro
						previewMode
						sellerId={data.store.storeId}
						seller={seller}
						sellerStats={sellerStats}
						followerStats={followerStats}
						productSeller={seller}
					/>
				}
			/>
		</div>
	);
}

export default function StorefrontProductPreviewDrawer({
	productId,
	productName,
	store,
	onClose,
}: StorefrontProductPreviewDrawerProps) {
	const t = useTranslations("seller.storefront");
	const tError = useTranslations("errors.storefront");
	const repo = useProductRepo();
	const categories = useQuery({
		queryKey: queryKeys.categories.publicTree(),
		queryFn: ({ signal }) => listCategories({ signal }),
		staleTime: 5 * 60 * 1000,
	});
	const [reloadKey, setReloadKey] = React.useState(0);
	const [loadState, setLoadState] = React.useState<PreviewLoadState>({
		status: "idle",
	});

	React.useEffect(() => {
		void reloadKey;
		if (!productId) {
			setLoadState({ status: "idle" });
			return;
		}

		let active = true;
		setLoadState({ status: "loading" });
		(async () => {
			try {
				const detail = await repo.get(productId);
				if (!active) return;
				const [reviewPage, reviewStats] = await Promise.all([
					fetchProductReviewsPage(productId, { pageSize: 6 }),
					fetchProductReviewStats(productId),
				]);
				const reviewsResult = {
					reviews: reviewPage.reviews,
					total: reviewStats.totalCount,
				};
				if (!active) return;
				setLoadState({
					status: "ready",
					data: { detail, reviewsResult },
				});
			} catch (err) {
				if (!active) return;
				setLoadState(
					ConnectError.from(err).code === Code.NotFound
						? { status: "unavailable" }
						: { status: "error" },
				);
			}
		})();

		return () => {
			active = false;
		};
	}, [productId, reloadKey, repo]);

	const preview = React.useMemo<ProductPreviewView | null>(
		() =>
			loadState.status === "ready"
				? {
						product: loadState.data.detail,
						store,
						categories: categories.data ?? [],
						reviewsResult: loadState.data.reviewsResult,
					}
				: null,
		[loadState, store, categories.data],
	);

	const description =
		preview !== null
			? preview.product.title || (productName ?? "")
			: productName || "以買家看到的公開資料呈現";

	return (
		<Drawer
			open={productId !== null}
			onClose={onClose}
			side="right"
			title="商品詳情預覽"
			description={description}
			closeLabel="關閉商品詳情預覽"
			className="storefront-product-preview-drawer max-w-[min(960px,72vw)] max-md:max-w-none max-md:rounded-none"
			overlayClassName="storefront-product-preview-drawer__overlay max-md:p-0"
			bodyClassName="storefront-product-preview-drawer__body p-0 [overscroll-behavior:contain]"
			data-storefront-product-preview-drawer="true"
		>
			{loadState.status === "loading" || loadState.status === "idle" ? (
				<DrawerSkeleton rows={5} className="p-6" />
			) : null}
			{preview ? <ProductPreviewDetail data={preview} /> : null}
			{loadState.status === "unavailable" ? (
				<div
					className="grid min-h-64 place-items-center px-6 py-12 text-center"
					role="status"
				>
					<div className="max-w-sm">
						<h3 className="m-0 text-lg font-bold text-hk-heading">
							{t("previewUnavailableTitle")}
						</h3>
						<p className="mb-0 mt-2 text-sm leading-6 text-hk-muted">
							{t("previewUnavailableBody")}
						</p>
					</div>
				</div>
			) : null}
			{loadState.status === "error" ? (
				<div
					className="grid min-h-64 place-items-center px-6 py-12 text-center"
					role="alert"
				>
					<div className="max-w-sm">
						<h3 className="m-0 text-lg font-bold text-hk-heading">
							{tError("productLoadFailed")}
						</h3>
						<p className="mb-5 mt-2 text-sm leading-6 text-hk-muted">
							{tError("productLoadFailedHint")}
						</p>
						<Button
							type="button"
							color="primary"
							onClick={() => setReloadKey((value) => value + 1)}
						>
							重新載入
						</Button>
					</div>
				</div>
			) : null}
		</Drawer>
	);
}
