"use client";

import { OrderStatus } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { useTranslations } from "next-intl";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import AppImage from "@/components/shared/AppImage";
import Link from "@/components/shared/Link";
import Button from "@/components/ui/Button";
import BuyerOrderRow from "@/features/account/screens/orders/BuyerOrderRow";
import OrderQuickActionDrawer from "@/features/account/screens/orders/OrderQuickActionDrawer";
import { orderStatusText } from "@/features/orders/components/orderPresentation";
import MeasuresAccountEntry from "@/features/seller/measures/MeasuresAccountEntry";
import PayoutsAccountEntry from "@/features/seller/payouts/PayoutsAccountEntry";
import { useZoneIdentity } from "@/lib/auth/zone-identity";
import { actionErrorText } from "@/lib/connect/error-text";
import { productCardPriceRange } from "@/lib/favorites/price";
import { displayableFavorites } from "@/lib/favorites/visible";
import {
	useCoupons,
	useFavorites,
	useFollowing,
	useMemberCards,
} from "@/lib/hooks/useAccount";
import {
	useBuyerOrderCounts,
	useBuyerOrderList,
} from "@/lib/hooks/useBuyerOrders";
import { useDefaultErrorText, useUiText } from "@/lib/i18n/ui-text";
import { imageUri } from "@/lib/media/image";

const TODO_BUCKETS = [
	{
		status: OrderStatus.PENDING_PAYMENT,
		href: "/account/orders?status=pending_payment",
		icon: "wallet",
	},
	{
		status: OrderStatus.PAID,
		href: "/account/orders?status=preparing",
		icon: "box",
	},
	{
		status: OrderStatus.SHIPPED,
		href: "/account/orders?status=shipping",
		icon: "truck",
	},
] as const;

const RECENT_ORDERS = 3;

const TODO_LINK =
	"grid grid-cols-[36px_1fr_auto_auto] items-center gap-3 py-3 px-3.5 rounded-[14px] no-underline text-inherit transition-[background,transform] duration-[120ms] hover:bg-[rgb(var(--color-ink-400-rgb)/0.08)] dark:hover:bg-[rgba(245,222,165,0.08)]";
const TODO_ICON =
	"inline-grid place-items-center w-9 h-9 rounded-xl bg-[rgb(var(--color-ink-400-rgb)/0.12)] text-[var(--color-primary,var(--color-ink-500))] dark:bg-[rgba(245,222,165,0.12)] dark:text-[#f5dea5]";

const STAT_CARD =
	"flex flex-col gap-1 py-[18px] px-5 rounded-[18px] bg-content1 border border-divider text-inherit no-underline shadow-[0_4px_16px_rgb(var(--color-ink-950-rgb)/0.04)] transition-[transform,box-shadow,border-color] duration-[160ms] hover:-translate-y-0.5 hover:border-[rgb(var(--color-ink-400-rgb)/0.4)] hover:shadow-[0_10px_28px_rgb(var(--color-ink-950-rgb)/0.08)] dark:bg-white/4 dark:backdrop-blur-[12px] dark:backdrop-saturate-[1.2] dark:border-[rgba(245,222,165,0.12)] dark:shadow-[inset_0_1px_0_rgba(245,222,165,0.1),0_12px_28px_rgba(0,0,0,0.32)] dark:text-foreground dark:hover:border-[rgba(241,205,112,0.4)]";
const STAT_CARD_LABEL =
	"text-xs text-foreground-soft font-semibold tracking-[0.04em]";
const STAT_CARD_VALUE =
	"font-display text-[length:clamp(22px,2.4vw,30px)] font-bold tracking-[var(--hkui-tracking-tight)] text-foreground leading-[1.1] dark:text-[var(--hk-text-strong,#f5e9c3)]";
const STAT_CARD_HINT = "text-xs text-foreground-soft leading-[1.4]";
const OVERVIEW_LINK =
	"ml-auto text-sm text-foreground-soft no-underline transition-colors duration-[120ms] hover:text-hkui-primary";
const SECTION_NOTE = "m-0 text-sm text-foreground-soft";

export default function AccountOverviewClient() {
	const identity = useZoneIdentity();
	const tCommon = useTranslations("common");
	const displayName = identity.nickname || tCommon("memberFallback");

	const t = useTranslations("buyerOrders.overview");
	const ut = useUiText();
	const recent = useBuyerOrderList(undefined, RECENT_ORDERS);
	const counts = useBuyerOrderCounts();
	const defaultErrors = useDefaultErrorText();
	const [activeOrderNo, setActiveOrderNo] = React.useState<string | null>(null);
	const coupons = useCoupons();
	const memberCards = useMemberCards();
	const favorites = useFavorites();
	const following = useFollowing();

	const visibleFavorites = React.useMemo(
		() => displayableFavorites(favorites.items),
		[favorites.items],
	);

	const usableCoupons = React.useMemo(
		() => coupons.my.filter((c) => c.status === "unused").length,
		[coupons.my],
	);

	return (
		<div className="flex flex-col gap-7 max-w-[920px]">
			<header>
				<h1 className="m-0 mb-1.5 text-[length:clamp(24px,2.2vw,32px)] font-bold tracking-[0.01em] text-foreground inline-flex items-center gap-2 dark:text-[var(--hk-text-strong,#f5e9c3)]">
					嗨，{displayName}{" "}
					<span
						className="inline-flex w-[1.2em] h-[1.2em] translate-y-0.5 [&>*]:w-full [&>*]:h-full"
						aria-hidden="true"
					>
						<AppIcon name="user" size={40} />
					</span>
				</h1>
				<p className="m-0 text-foreground-soft text-sm">
					消費紀錄、優惠券、追蹤的賣家動態都在這裡，一眼掌握。
				</p>
			</header>

			<MeasuresAccountEntry />
			<PayoutsAccountEntry />

			<section
				className="grid grid-cols-[repeat(auto-fit,minmax(180px,1fr))] gap-3.5"
				aria-label={t("statsLabel")}
			>
				<Link href="/account/coupons" className={STAT_CARD}>
					<small className={STAT_CARD_LABEL}>可用優惠券</small>
					<strong className={STAT_CARD_VALUE}>
						{usableCoupons.toLocaleString()}
					</strong>
					<span className={STAT_CARD_HINT}>{coupons.my.length} 張總計</span>
				</Link>
				<Link href="/account/wallet" className={STAT_CARD}>
					<small className={STAT_CARD_LABEL}>會員卡</small>
					<strong className={STAT_CARD_VALUE}>
						{memberCards.cards.length.toLocaleString()}
					</strong>
					<span className={STAT_CARD_HINT}>消費過的商家</span>
				</Link>
				<Link href="/account/favorites" className={STAT_CARD}>
					<small className={STAT_CARD_LABEL}>收藏商品</small>
					<strong className={STAT_CARD_VALUE}>
						{visibleFavorites.length.toLocaleString()}
					</strong>
					<span className={STAT_CARD_HINT}>常買回購靈感</span>
				</Link>
				<Link href="/account/recent" className={STAT_CARD}>
					<small className={STAT_CARD_LABEL}>追蹤賣家</small>
					<strong className={STAT_CARD_VALUE}>
						{following.items.length.toLocaleString()}
					</strong>
					<span className={STAT_CARD_HINT}>新動態會在下方更新</span>
				</Link>
			</section>

			<div className="grid grid-cols-[minmax(0,0.9fr)_minmax(0,1.3fr)] gap-5 items-stretch max-[960px]:grid-cols-1">
				<section
					className="seller-card flex flex-col gap-3"
					aria-label="訂單待辦"
				>
					<header className="seller-card__head">
						<h2>訂單待辦</h2>
					</header>
					<ul className="list-none m-0 p-0 flex flex-col gap-1">
						{TODO_BUCKETS.map((bucket) => {
							const count = counts?.[bucket.status];
							return (
								<li key={bucket.status}>
									<Link href={bucket.href} className={TODO_LINK}>
										<span className={TODO_ICON} aria-hidden="true">
											<AppIcon name={bucket.icon} size={20} />
										</span>
										<span className="text-base font-semibold text-foreground">
											{orderStatusText(ut, bucket.status)}
										</span>
										<span
											className="font-display font-bold text-lg text-hkui-primary min-w-[28px] text-right data-[empty=true]:text-foreground-muted data-[empty=true]:font-medium dark:text-[#f5dea5]"
											data-empty={!count || undefined}
										>
											{count?.toLocaleString() ?? "—"}
										</span>
										<span
											className="text-foreground-muted text-lg"
											aria-hidden="true"
										>
											›
										</span>
									</Link>
								</li>
							);
						})}
						<li>
							<Link href="/account/reviews" className={TODO_LINK}>
								<span className={TODO_ICON} aria-hidden="true">
									<AppIcon name="chat" size={20} />
								</span>
								<span className="text-base font-semibold text-foreground">
									{t("pendingReview")}
								</span>
								<span />
								<span
									className="text-foreground-muted text-lg"
									aria-hidden="true"
								>
									›
								</span>
							</Link>
						</li>
					</ul>
				</section>

				<section
					className="seller-card flex flex-col gap-3"
					aria-label={t("recentTitle")}
				>
					<header className="seller-card__head">
						<h2>{t("recentTitle")}</h2>
						<Link href="/account/orders" className={OVERVIEW_LINK}>
							{t("viewAll")} ›
						</Link>
					</header>
					{recent.error ? (
						<div className="flex flex-wrap items-center gap-3">
							<p className="m-0 text-sm text-danger-700" role="alert">
								{actionErrorText(recent.error, defaultErrors)}
							</p>
							<Button
								size="sm"
								variant="bordered"
								color="default"
								onClick={() => void recent.retry()}
							>
								{tCommon("retry")}
							</Button>
						</div>
					) : null}
					{recent.loading && recent.orders.length === 0 ? (
						<p className={SECTION_NOTE}>{t("loading")}</p>
					) : recent.orders.length === 0 ? (
						recent.error ? null : (
							<p className={SECTION_NOTE}>{t("empty")}</p>
						)
					) : (
						<ul className="list-none m-0 p-0 flex flex-col gap-3">
							{recent.orders.map((order) => (
								<BuyerOrderRow
									key={order.orderNo}
									order={order}
									onOpen={setActiveOrderNo}
								/>
							))}
						</ul>
					)}
				</section>
			</div>

			<section className="seller-card" aria-label="收藏與回購">
				<header className="seller-card__head">
					<h2>收藏與回購</h2>
					<Link href="/account/favorites" className={OVERVIEW_LINK}>
						全部收藏 ›
					</Link>
				</header>
				{(() => {
					return visibleFavorites.length === 0 ? (
						favorites.items.length === 0 ? (
							<p className={SECTION_NOTE}>
								還沒有收藏商品。逛逛{" "}
								<Link
									href="/market/products"
									className="text-hkui-primary underline underline-offset-[3px]"
								>
									市集商品
								</Link>{" "}
								把喜歡的加進收藏，下次回購一鍵搞定。
							</p>
						) : null
					) : (
						<ul className="list-none m-0 pt-1 px-1 pb-2 grid grid-flow-col auto-cols-[minmax(180px,200px)] gap-3 overflow-x-auto snap-x snap-proximity [scrollbar-width:thin]">
							{visibleFavorites.slice(0, 12).map((fav) => {
								const product = fav.product;
								if (!product) return null;
								const productImage = imageUri(product.image, "card");
								const { min: priceMin, max: priceMax } =
									productCardPriceRange(product);
								const priceLabel =
									priceMin && priceMax && priceMin !== priceMax
										? `NT$ ${priceMin.toLocaleString()} – ${priceMax.toLocaleString()}`
										: priceMin
											? `NT$ ${priceMin.toLocaleString()}`
											: "";
								return (
									<li key={product.id} className="snap-start">
										<Link
											href={`/products/${product.id}`}
											className="flex flex-col gap-2 p-2.5 rounded-[14px] border border-divider bg-content1 no-underline text-inherit transition-[transform,border-color,box-shadow] duration-[160ms] hover:-translate-y-0.5 hover:border-[rgb(var(--color-ink-400-rgb)/0.4)] hover:shadow-[0_10px_24px_rgb(var(--color-ink-950-rgb)/0.08)] dark:hover:border-[rgba(241,205,112,0.36)] dark:hover:shadow-[0_10px_24px_rgba(0,0,0,0.36)]"
										>
											<span className="block w-full aspect-square overflow-hidden rounded-[10px] bg-[rgb(var(--color-ink-400-rgb)/0.08)]">
												{productImage ? (
													<AppImage
														src={productImage}
														alt={product.name}
														width={120}
														height={120}
														unoptimized
														className="w-full h-full object-cover"
													/>
												) : null}
											</span>
											<span className="flex flex-col gap-0.5 min-w-0">
												<strong className="text-sm font-semibold text-foreground line-clamp-2">
													{product.name}
												</strong>
												{product.store?.name ? (
													<small className="text-xs text-foreground-soft overflow-hidden text-ellipsis whitespace-nowrap">
														{product.store.name}
													</small>
												) : null}
												{priceLabel ? (
													<span className="mt-0.5 text-sm font-bold text-hkui-primary dark:text-[#f5dea5]">
														{priceLabel}
													</span>
												) : null}
											</span>
										</Link>
									</li>
								);
							})}
						</ul>
					);
				})()}
			</section>

			<OrderQuickActionDrawer
				orderNo={activeOrderNo}
				onClose={() => setActiveOrderNo(null)}
			/>
		</div>
	);
}
