"use client";

import type { ProductDescriptionBlock } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { useTranslations } from "next-intl";
import type { ReactNode } from "react";
import Link from "@/components/shared/Link";
import { Stars } from "@/components/ui/Stars";
import ProductBackButton from "@/features/product/components/ProductBackButton";
import ProductGallery from "@/features/product/components/ProductGallery";
import ProductPurchaseBox from "@/features/product/components/ProductPurchaseBox";
import ProductReviewsSection from "@/features/product/components/ProductReviewsSection";
import ProductSellerIntro from "@/features/product/components/ProductSellerIntro";
import { ProductViewTracker } from "@/features/product/ProductViewTracker";
import ReportMenu from "@/features/report/ReportMenu";
import { imageUri } from "@/lib/media/image";
import type { ProductDetailView } from "./detailView";

export interface ProductDetailLayoutProps {
	view: ProductDetailView;
	productId: string;
	seller?: unknown;
	sellerStats?: unknown;
	reviews: ProductReview[];
	reviewTotal: number;
	previewMode?: boolean;

	sellerIntroSlot?: ReactNode;

	reviewsSlot?: ReactNode;
}

export interface ProductReview {
	id?: number | string;
	reviewId?: number | string;
	author?: string;
	avatar?: string;
	rating?: unknown;
	text?: string;
	content?: string;
	photos?: unknown;
	date?: string;
	createdAt?: string;
	created_at?: number;

	isMine?: boolean;
}

export function productSellerRecord(view: ProductDetailView) {
	const store = view.store;
	if (!store) return null;
	return {
		storeId: store.id,
		storeCode: store.storeCode,
		name: store.name,
		logoUrl: imageUri(store.logo, "avatar") ?? "",
		address: store.location,
	};
}

function DescriptionBlock({
	block,
	keyBase,
	productName,
}: {
	block: ProductDescriptionBlock["block"];
	keyBase: string;
	productName: string;
}) {
	switch (block.case) {
		case "paragraph":
			return (
				<p className="whitespace-pre-wrap break-words m-0">{block.value}</p>
			);
		case "bulletList":
			return (
				<ul className="list-disc pl-6 space-y-1 break-words m-0">
					{block.value.items.map((item, i) => (
						// biome-ignore lint/suspicious/noArrayIndexKey: list items are positional
						<li key={`${keyBase}-li${i}`}>{item}</li>
					))}
				</ul>
			);
		case "table":
			return (
				<div className="overflow-x-auto">
					<table className="w-full border-collapse text-[0.95rem]">
						<tbody>
							{block.value.rows.map((row, ri) => (
								// biome-ignore lint/suspicious/noArrayIndexKey: table rows are positional
								<tr key={`${keyBase}-row${ri}`}>
									{row.cells.map((cell, ci) => (
										<td
											// biome-ignore lint/suspicious/noArrayIndexKey: table cells are positional
											key={`${keyBase}-c${ri}-${ci}`}
											className="border px-3 py-2 align-top break-words"
										>
											{cell}
										</td>
									))}
								</tr>
							))}
						</tbody>
					</table>
				</div>
			);
		case "image": {
			const src = imageUri(block.value.image, "detail");
			if (!src) return null;
			return (
				// biome-ignore lint/performance/noImgElement: description images carry no dimensions
				<img
					src={src}
					alt={block.value.alt.trim() || productName}
					width={800}
					height={600}
					loading="eager"
					className="product-detail-layout__description-image block h-auto w-full max-w-full"
					style={{
						display: "block",
						width: "100%",
						maxWidth: "100%",
						height: "auto",
						aspectRatio: "auto 4 / 3",
					}}
				/>
			);
		}
		default:
			return null;
	}
}

export default function ProductDetailLayout({
	view,
	productId,
	seller,
	sellerStats,
	reviews,
	reviewTotal,
	previewMode = false,
	sellerIntroSlot,
	reviewsSlot,
}: ProductDetailLayoutProps) {
	const productName = view.title.trim() || "—";
	const sellerStoreId = view.store?.id ?? "";
	const sellerLocation = view.store?.location ?? "";
	const sellerNameForCart = view.store?.name || "Hawkr 選品";
	const categoryTrail = view.categoryTrail.map((c) => c.name);
	const t = useTranslations("product.detail");
	const categoryName = categoryTrail.at(-1) ?? t("uncategorized");
	const skus = view.skus.map((sku, i) =>
		sku.name
			? sku
			: {
					...sku,
					name:
						view.skus.length === 1
							? t("skuDefault")
							: t("skuIndexed", { n: i + 1 }),
				},
	);
	const firstParagraph = view.description.find(
		(d) => d.block.case === "paragraph",
	)?.block.value;
	const summary = typeof firstParagraph === "string" ? firstParagraph : "";
	const rating = view.ratingAverage;

	return (
		<section
			className="product-detail-layout max-w-[1440px] mx-auto pt-[var(--page-start-gap,6px)] px-6 pb-[60px] max-md:pt-[var(--page-start-gap,16px)] max-md:px-4 max-md:pb-10"
			data-hk-page-content-ready={previewMode ? undefined : "product-detail"}
			data-hk-product-detail-id={previewMode ? undefined : productId}
		>
			{previewMode ? null : <ProductViewTracker productId={productId} />}
			<div className="mt-3.5 mb-[26px] flex items-center justify-between gap-4 max-md:mt-0 max-md:mb-3 max-md:gap-3">
				{previewMode ? null : (
					<div className="shrink-0">
						<ProductBackButton />
					</div>
				)}
				<nav
					className="ml-auto flex min-w-0 flex-1 items-center justify-end flex-wrap gap-2.5 min-h-8 text-hk-muted text-[1.0625rem] font-semibold leading-[1.4] max-md:gap-2 max-md:text-sm"
					aria-label="商品路徑"
				>
					{categoryTrail.map((name, index) => {
						const isLeaf = index === categoryTrail.length - 1;
						return (
							// biome-ignore lint/suspicious/noArrayIndexKey: index = category level
							<span key={`crumb-${index}-${name}`} className="contents">
								{index > 0 ? (
									<span
										aria-hidden="true"
										className="text-hk-muted/50 font-medium"
									>
										/
									</span>
								) : null}
								{previewMode ? (
									<span
										aria-current={isLeaf ? "page" : undefined}
										className={
											isLeaf ? "text-hk-heading font-bold" : "text-hk-body"
										}
									>
										{name}
									</span>
								) : (
									<Link
										href={`/market/products?categories=${encodeURIComponent(name)}`}
										aria-current={isLeaf ? "page" : undefined}
										className={
											isLeaf
												? "text-hk-heading font-bold no-underline transition-colors duration-[160ms] ease-in-out hover:text-hk-primary"
												: "text-hk-body no-underline transition-colors duration-[160ms] ease-in-out hover:text-hk-primary"
										}
									>
										{name}
									</Link>
								)}
							</span>
						);
					})}
				</nav>
			</div>
			<div className="product-detail-layout__card public-section-surface rounded-[36px] p-10 border-[3px] border-hk-border-soft mb-8 max-lg:p-7 max-lg:rounded-[28px] max-md:p-5 max-md:rounded-hk-xl max-md:border-2 glass-card">
				<div className="product-detail-layout__hero grid grid-cols-2 gap-12 items-start max-lg:grid-cols-1 max-lg:gap-8">
					<ProductGallery
						images={view.images}
						productName={productName}
						tags={view.tags}
					/>

					<div className="flex flex-col gap-3">
						<div className="product-detail-layout__identity grid grid-cols-[minmax(0,1fr)_minmax(190px,230px)] gap-5 items-start max-md:grid-cols-1 max-md:gap-4">
							<div className="min-w-0">
								<div className="flex items-start justify-between gap-2">
									<h1 className="[font-family:var(--font-primary)] text-4xl font-bold text-hk-heading m-0 leading-[1.3] max-lg:text-[1.75rem] max-md:text-2xl max-sm:text-xl">
										{productName}
									</h1>
									{!previewMode && sellerStoreId ? (
										<ReportMenu
											storeId={sellerStoreId}
											product={{ id: productId, name: productName }}
											className="shrink-0"
										/>
									) : null}
								</div>
								<div className="flex gap-2">
									<span className="text-[0.8125rem] text-hk-muted">
										商品分類 / {categoryName}
									</span>
								</div>
							</div>
							{sellerStoreId
								? (sellerIntroSlot ?? (
										<ProductSellerIntro
											sellerId={sellerStoreId}
											seller={seller}
											sellerStats={sellerStats}
											productSeller={productSellerRecord(view)}
										/>
									))
								: null}
						</div>
						{sellerLocation ? (
							<div className="flex items-center gap-2 text-sm text-hk-body my-1">
								<svg
									width="16"
									height="16"
									viewBox="0 0 24 24"
									fill="none"
									stroke="var(--action-primary)"
									strokeWidth="2"
									aria-hidden="true"
									focusable="false"
								>
									<path d="M21 10c0 7-9 13-9 13s-9-6-9-13a9 9 0 0118 0z" />
									<circle cx="12" cy="10" r="3" />
								</svg>
								<span>{sellerLocation}</span>
							</div>
						) : null}

						<div className="flex items-center gap-2.5">
							{(() => {
								const r = rating;
								if (r == null) {
									return (
										<span className="text-sm text-hk-muted">尚無評價</span>
									);
								}
								return (
									<button
										type="button"
										onClick={() => {
											document
												.getElementById("product-reviews")
												?.scrollIntoView({
													behavior: "smooth",
													block: "start",
												});
										}}
										className="group flex items-center gap-2.5 m-0 p-0 bg-transparent border-0 appearance-none cursor-pointer rounded focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-hk-primary"
										aria-label={`查看 ${reviewTotal} 則商品評價`}
									>
										<div className="flex gap-0.5">
											<Stars count={Math.round(r)} />
										</div>
										<span className="text-sm text-hk-muted group-hover:underline">
											{r.toFixed(1)} ({reviewTotal}則評價)
										</span>
									</button>
								);
							})()}
						</div>

						<p className="text-sm text-hk-body leading-[1.6] m-0">{summary}</p>

						<ProductPurchaseBox
							item={{
								id: productId,
								name: productName,
								image: imageUri(view.images[0], "card"),
								sellerName: sellerNameForCart,
								href: previewMode
									? `#preview-${productId}`
									: `/products/${productId}`,
							}}
							skus={skus}
							previewMode={previewMode}
							{...(categoryTrail.length > 0
								? {
										similarHref: `/market/products?categories=${encodeURIComponent(categoryTrail.at(-1) ?? "")}`,
									}
								: {})}
						/>
					</div>
				</div>
			</div>

			{view.description.length ? (
				<div className="mb-8">
					<h2 className="text-[1.375rem] font-bold text-hk-heading m-0 mb-4">
						詳細說明
					</h2>
					<div className="public-section-surface bg-white/85 backdrop-blur-[12px] border-[1.5px] border-white/60 rounded-hk-xl py-7 px-8 max-md:p-5 max-md:rounded-2xl dark:bg-white/4 dark:backdrop-blur-[12px] dark:backdrop-saturate-[120%] dark:border-[#f5dea5]/14">
						{view.description.map((d, index) => {
							const blockKey = `desc-${d.block.case ?? "block"}-${index}`;
							return (
								<div key={blockKey} className={index > 0 ? "mt-[14px]" : ""}>
									<DescriptionBlock
										block={d.block}
										keyBase={blockKey}
										productName={productName}
									/>
								</div>
							);
						})}
					</div>
				</div>
			) : null}

			{reviewsSlot ?? (
				<ProductReviewsSection reviews={reviews} reviewTotal={reviewTotal} />
			)}
		</section>
	);
}
