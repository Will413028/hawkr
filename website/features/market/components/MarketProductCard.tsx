"use client";

import { catalogProductAvailability } from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import * as React from "react";
import AddToCartButton from "@/components/shared/AddToCartButton";
import AppIcon from "@/components/shared/AppIcon";
import AppImage from "@/components/shared/AppImage";
import Avatar from "@/components/shared/Avatar";
import FavoriteButton from "@/components/shared/FavoriteButton";
import Link from "@/components/shared/Link";
import RestockNotifyButton from "@/components/shared/RestockNotifyButton";
import type { MarketProductItem } from "@/features/market/components/MarketProductsList";
import { trackSelectItem } from "@/lib/analytics/events";
import type { ResolvedCartInput } from "@/lib/cart";
import { ProductAvailability } from "@/lib/catalog/public";
import { useUiText } from "@/lib/i18n/ui-text";
import { resolveCdnUrl } from "@/lib/media/cdn";
import { sellerPath } from "@/lib/seo/urls";

interface Props {
	product: MarketProductItem;
	priority?: boolean;

	imageLoading?: "eager" | "lazy";

	listContext?: { listId: string; listName: string };
	index?: number;

	previewMode?: boolean;

	storefrontPreviewMode?: boolean;
}

function formatCompactCount(value: number): string {
	if (value < 10000) return String(value);
	const wan = Math.round((value / 10000) * 10) / 10;
	return `${wan}萬`;
}

const CART_BUTTON_LAYOUT =
	"market-product-card__cart-btn relative z-20 inline-flex h-10 items-center justify-center gap-1.5 border-0 rounded-hk-pill px-3.5 text-[0.8125rem] font-extrabold cursor-pointer";
const CART_BUTTON_TONE =
	"bg-hk-secondary-soft text-hk-primary-strong transition-colors hover:bg-hk-primary-strong hover:text-hk-cream disabled:pointer-events-auto disabled:cursor-not-allowed disabled:bg-hk-secondary-soft/45 dark:bg-hk-ink-500 dark:text-hk-cream dark:shadow-[inset_0_0_0_1px_rgba(245,222,165,0.18)] dark:hover:bg-hk-ink-400 dark:disabled:bg-white/12 dark:disabled:text-hk-ink-100/45";

function MarketProductCard({
	product,
	priority = false,
	imageLoading = "lazy",
	listContext,
	index,
	previewMode = false,
	storefrontPreviewMode = false,
}: Props) {
	const t = useTranslations("product.card");
	const imageSrc = resolveCdnUrl(product.image);

	const soldLabel =
		product.salesCount > 0
			? `已售出 ${formatCompactCount(product.salesCount)}`
			: null;
	const sellerHref = sellerPath(product.sellerStoreCode);
	const ut = useUiText();
	const restockable = product.availability === ProductAvailability.OUT_OF_STOCK;
	const availabilityMessage =
		product.availability === ProductAvailability.IN_STOCK
			? undefined
			: catalogProductAvailability(product.availability);
	const availabilityLabel = availabilityMessage ? ut(availabilityMessage) : "";
	const soldOut = availabilityLabel !== "";
	return (
		<article
			className="market-product-card relative isolate overflow-hidden border border-hk-border-soft rounded-hk-xl bg-hk-surface-card text-inherit no-underline shadow-hk-card max-[840px]:rounded-hk-lg dark:bg-white/4 dark:backdrop-blur-md dark:saturate-[1.2] dark:border-[rgba(245,222,165,0.12)] dark:shadow-[inset_0_1px_0_rgba(255,255,255,0.06),0_12px_28px_rgba(0,0,0,0.32)]"
			data-on-sale={product.isOnSale ? "true" : undefined}
		>
			<Link
				href={product.href}
				aria-label={`查看商品：${product.name}`}
				aria-haspopup={storefrontPreviewMode ? "dialog" : undefined}
				aria-expanded={storefrontPreviewMode ? false : undefined}
				data-market-product-primary-link=""
				data-storefront-product-preview-trigger={
					storefrontPreviewMode ? "true" : undefined
				}
				className="absolute inset-0 z-10 rounded-hk-xl no-underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-hk-primary max-[840px]:rounded-hk-lg"
				onClick={(event) => {
					if (event.defaultPrevented || !listContext) return;
					try {
						trackSelectItem(product, listContext, index);
					} catch {}
				}}
			>
				<span className="sr-only">查看商品：{product.name}</span>
			</Link>
			{previewMode ? (
				<span
					role="status"
					aria-label="預覽模式"
					className="pointer-events-none absolute right-[18px] top-[18px] z-20 inline-flex items-center h-[26px] px-3 rounded-full bg-hk-warning text-white text-xs font-bold tracking-[0.02em] shadow-[0_1px_4px_rgba(0,0,0,0.18)] max-[840px]:right-2.5 max-[840px]:top-2.5 max-[840px]:h-[20px] max-[840px]:px-2 max-[840px]:text-[0.625rem]"
				>
					預覽
				</span>
			) : (
				<FavoriteButton
					productId={product.id}
					productName={product.name}
					initialFavorited={product.isFavorited}
					count={product.favoriteCount}
					className="absolute right-[18px] top-[18px] z-20 max-[840px]:right-2.5 max-[840px]:top-2.5"
					size={16}
				/>
			)}
			<div className="market-product-card__media relative block p-3 max-[840px]:p-1.5">
				<div
					className="relative w-full aspect-[4/3] overflow-hidden rounded-[18px] bg-hk-surface-panel max-[840px]:rounded-[10px]"
					data-zoom-card=""
				>
					<AppImage
						src={imageSrc}
						alt={product.name}
						fill
						preset="card"
						sizes="(max-width: 360px) 100vw, (max-width: 680px) 50vw, (max-width: 1120px) 33vw, 360px"
						priority={priority}
						loading={priority ? undefined : imageLoading}
						fetchPriority={priority ? undefined : "low"}
						className="object-cover"
					/>
				</div>
			</div>
			<div className="market-product-card__body p-[0_16px_16px] max-[840px]:p-[0_8px_10px]">
				<h2 className="[font-family:var(--font-primary)] m-[12px_0_6px] text-hk-heading text-base leading-[1.45] tracking-normal max-[840px]:m-[8px_0_4px] max-[840px]:text-sm max-[840px]:leading-[1.3] line-clamp-2 min-h-[2.6em] max-[840px]:min-h-[2.6em]">
					{product.name}
				</h2>
				<p className="m-0 flex items-center gap-1.5 text-hk-muted text-xs leading-[1.45] max-[840px]:gap-1 max-[840px]:text-[0.6875rem] max-[840px]:leading-[1.35]">
					{sellerHref ? (
						<Link
							href={sellerHref}
							className="relative z-20 flex min-w-0 items-center gap-1.5 text-inherit no-underline transition-colors hover:text-hk-primary max-[840px]:gap-1"
						>
							<Avatar
								src={product.sellerAvatar}
								name={product.sellerName}
								alt={product.sellerName}
								entity="seller"
								loading={imageLoading}
								fetchPriority="low"
								className="size-5 shrink-0 rounded-full object-cover max-[840px]:size-4"
								fallbackClassName="grid place-items-center bg-hk-primary-subtle text-[0.625rem] font-bold text-hk-accent-on-tint"
								fallback="empty"
							/>
							<span className="truncate">{product.sellerName}</span>
						</Link>
					) : (
						<span className="flex min-w-0 items-center gap-1.5 max-[840px]:gap-1">
							<Avatar
								src={product.sellerAvatar}
								name={product.sellerName}
								alt={product.sellerName}
								entity="seller"
								loading={imageLoading}
								fetchPriority="low"
								className="size-5 shrink-0 rounded-full object-cover max-[840px]:size-4"
								fallbackClassName="grid place-items-center bg-hk-primary-subtle text-[0.625rem] font-bold text-hk-accent-on-tint"
								fallback="empty"
							/>
							<span className="truncate">{product.sellerName}</span>
						</span>
					)}
				</p>
				<small className="mt-2 flex flex-wrap items-baseline justify-between gap-x-2 text-hk-muted text-xs max-[840px]:mt-1 max-[840px]:text-[0.6875rem] max-[840px]:leading-[1.35]">
					<span>
						{product.rating != null
							? `★ ${product.rating.toFixed(1)}｜${product.reviews} 則評價`
							: "尚無評價"}
					</span>
					{soldLabel || soldOut ? (
						<span className="whitespace-nowrap">
							{soldLabel}
							{soldLabel && soldOut ? "｜" : null}
							{soldOut ? (
								<span className="font-bold text-hk-danger">
									{availabilityLabel}
								</span>
							) : null}
						</span>
					) : null}
				</small>
				<div className="market-product-card__price-row flex items-baseline gap-2 mt-2.5 flex-wrap max-[840px]:gap-1 max-[840px]:mt-1.5">
					<b className="block m-0 text-hk-primary text-lg leading-[1.34] max-[840px]:text-base max-[840px]:leading-[1.2]">
						{product.price}
					</b>
					{product.isOnSale && product.originalPrice ? (
						<s className="market-product-card__price-original text-[rgb(136,136,136,0.85)] text-[0.8125rem] font-medium line-through decoration-[1.2px] max-[840px]:text-[0.6875rem]">
							{product.originalPrice}
						</s>
					) : null}
				</div>
				<div className="market-product-card__buy-row mt-3 flex items-center gap-2 max-[840px]:mt-1.5">
					{restockable && !previewMode ? (
						<RestockNotifyButton
							className={`${CART_BUTTON_LAYOUT} flex-1 disabled:pointer-events-auto disabled:cursor-not-allowed disabled:opacity-70`}
							href={product.href}
							productName={product.name}
						/>
					) : product.singleSkuId && !soldOut ? (
						<AddToCartButton
							className={`${CART_BUTTON_LAYOUT} ${CART_BUTTON_TONE} flex-1`}
							item={
								{
									id: product.id,
									productId: product.id,
									skuId: product.singleSkuId,
									name: product.name,
									price: product.price,
									image: product.image,
									sellerName: product.sellerName,
									href: product.href,
									quantity: 1,
								} satisfies ResolvedCartInput
							}
							disabled={previewMode}
							addedLabel={
								<span className="inline-flex animate-hk-fade-in items-center justify-center">
									<AppIcon
										name="check"
										size={24}
										style={{ color: "var(--color-hk-cream)" }}
									/>
									<span className="sr-only">已加入購物車</span>
								</span>
							}
							ariaLabel={
								previewMode
									? `預覽模式：${product.name}`
									: t("addToCart", { name: product.name })
							}
						>
							<span className="market-product-card__cart-btn-label">
								加入購物車
							</span>
							<AppIcon
								className="market-product-card__cart-btn-icon"
								name="bag"
								size={22}
								style={{ color: "var(--icon-accent)" }}
							/>
						</AddToCartButton>
					) : previewMode ? (
						<button
							type="button"
							disabled
							aria-label={t("previewLabel", { name: product.name })}
							className={`${CART_BUTTON_LAYOUT} ${CART_BUTTON_TONE} flex-1`}
						>
							<span className="market-product-card__cart-btn-label">
								{t("chooseVariant")}
							</span>
						</button>
					) : (
						<Link
							href={product.href}
							aria-label={t("chooseVariantLabel", { name: product.name })}
							className={`${CART_BUTTON_LAYOUT} ${CART_BUTTON_TONE} flex-1 no-underline`}
						>
							<span className="market-product-card__cart-btn-label">
								{t("chooseVariant")}
							</span>
						</Link>
					)}
				</div>
			</div>
		</article>
	);
}

export default React.memo(MarketProductCard);
