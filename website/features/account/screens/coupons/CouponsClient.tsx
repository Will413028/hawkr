"use client";

import { errorText } from "@hawkr/api/connect/errors";
import { commonStoreCardClosedStore } from "@hawkr/ui-text/keys";
import { keepPreviousData, skipToken, useQuery } from "@tanstack/react-query";
import { useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import * as React from "react";
import Avatar from "@/components/shared/Avatar";
import ClaimableCoupons from "@/components/shared/coupon/ClaimableCoupons";
import CouponTicket from "@/components/shared/coupon/CouponTicket";
import Link from "@/components/shared/Link";
import { ScPill } from "@/components/shared/ScPrimitives";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import { AccountEmptyStateIcon } from "@/features/account/components/AccountEmptyIcon";
import { accountQueryFn, accountQueryPending } from "@/lib/auth/account-query";
import { useAccountStatus } from "@/lib/auth/use-account-status";
import {
	type CouponItem,
	fetchMyCoupons,
	type MyCouponItem,
} from "@/lib/coupons/repo";
import { formatTaipeiDate } from "@/lib/date/taipei";
import { useQueryIdentity } from "@/lib/hooks/useQueryIdentity";
import { useDefaultErrorText, useUiText } from "@/lib/i18n/ui-text";
import { queryKeys } from "@/lib/query/keys";
import { useStoreCardViews } from "@/lib/seller/useStoreCardViews";

const CLAIMABLE_TAB = "claimable";

const TABS: Array<{ value: string; label: string }> = [
	{ value: "unused", label: "可使用" },
	{ value: "used", label: "已使用" },
	{ value: "expired", label: "已過期" },
];

const formatExpire = formatTaipeiDate;

function tabOf(value: string): string {
	return value === CLAIMABLE_TAB || TABS.some((tab) => tab.value === value)
		? value
		: "unused";
}

export default function CouponsClient() {
	const tCoupons = useTranslations("account.coupons");
	const status = useAccountStatus();
	const identity = useQueryIdentity();
	const defaults = useDefaultErrorText();
	const ut = useUiText();
	const closedStoreName = ut(commonStoreCardClosedStore());
	const t = useTranslations("coupons");
	const tabParam = useSearchParams()?.get("tab") ?? "";
	const [tab, setTab] = React.useState(() => tabOf(tabParam));
	React.useEffect(() => setTab(tabOf(tabParam)), [tabParam]);
	const claimable = tab === CLAIMABLE_TAB;
	const selectTab = (value: string) => {
		setTab(value);
		const url = new URL(window.location.href);
		if (value === "unused") url.searchParams.delete("tab");
		else url.searchParams.set("tab", value);
		window.history.replaceState(window.history.state, "", url);
	};

	const query = useQuery({
		queryKey: queryKeys.buyer.coupons(identity, { status: tab, pageSize: 50 }),
		queryFn: claimable
			? skipToken
			: accountQueryFn(status, () =>
					fetchMyCoupons({ status: tab, pageSize: 50 }),
				),
		placeholderData: keepPreviousData,
	});
	const list: Array<MyCouponItem | CouponItem> = query.data ?? [];
	const { views: storeViews } = useStoreCardViews(
		list.flatMap((c) => (c.applicableStoreId ? [c.applicableStoreId] : [])),
	);
	const loading = accountQueryPending(status, query.isLoading);
	const error = query.error ? errorText(query.error, defaults) : null;

	return (
		<div className="coupons-page">
			<SellerPageShell
				title="優惠券"
				subtitle={tCoupons("subtitle")}
				toolbar={
					<div className="flex flex-wrap gap-2">
						{[...TABS, { value: CLAIMABLE_TAB, label: t("claimableTab") }].map(
							(item) => (
								<ScPill
									key={item.value}
									as="button"
									active={tab === item.value}
									onClick={() => selectTab(item.value)}
								>
									{item.label}
								</ScPill>
							),
						)}
					</div>
				}
			>
				{claimable ? <ClaimableCoupons layout="account" /> : null}

				{!claimable && error && (
					<p className="text-danger-700 text-sm font-semibold" role="alert">
						{error}
					</p>
				)}

				{claimable ? null : loading && list.length === 0 ? (
					<p className="text-foreground-soft text-sm">載入中…</p>
				) : list.length === 0 ? (
					<div className="flex flex-col items-center justify-center gap-3 py-8 px-5 text-center text-foreground-soft">
						<AccountEmptyStateIcon variant="coupons" />
						<p className="text-base font-extrabold text-foreground">
							{t("emptyTitle")}
						</p>
						<p className="max-w-[32ch] text-sm leading-relaxed">
							{t("emptyHint")}
						</p>
					</div>
				) : (
					<ul className="flex flex-col gap-3">
						{list.map((c) => {
							const my = c as MyCouponItem;
							const status = my.status;
							const isUsed = status === "used" || status === "expired";
							const expiry = c.expires_at
								? t("validUntil", { date: formatExpire(c.expires_at) })
								: "";

							const storeName = c.sellerName;
							const sellerName = storeName ?? closedStoreName;
							const storeView =
								c.hasStore && c.applicableStoreId
									? storeViews.get(c.applicableStoreId)
									: undefined;
							const sellerHref = storeView?.href || null;

							const statusColor =
								status === "used"
									? "bg-default-100 text-default-600 dark:bg-hk-ink-100/8 dark:text-hk-ink-100/60"
									: status === "expired"
										? "bg-danger-50 text-danger-700 dark:bg-[#da6e6e]/16 dark:text-[#e6a3a3]"
										: "bg-success-50 text-success-700 dark:bg-hk-ink-300/18 dark:text-hk-ink-200";

							return (
								<CouponTicket
									key={String(c.id)}
									coupon={c}
									dimmed={isUsed}
									expiry={expiry}
									storeLine={
										c.hasStore ? (
											sellerHref ? (
												<Link
													href={sellerHref}
													className="group inline-flex items-center gap-1.5 text-xs no-underline max-w-full min-w-0 mb-0.5 text-hkui-primary-700 dark:text-hk-ink-200 cursor-pointer"
													aria-label={`查看 ${sellerName} 的店面`}
												>
													<span className="inline-flex items-center justify-center w-5 h-5 rounded-full overflow-hidden bg-default-100 dark:bg-hk-ink-100/8 shrink-0">
														<Avatar
															className="w-full h-full object-cover"
															src={c.sellerAvatarUrl}
															name={sellerName}
															alt=""
															entity="seller"
															fallback="empty"
														/>
													</span>
													<span className="truncate min-w-0 group-hover:underline">
														{sellerName}
													</span>
												</Link>
											) : (
												<span className="inline-flex items-center gap-1.5 text-xs text-foreground-soft dark:text-hk-ink-100/70 no-underline max-w-full min-w-0 mb-0.5">
													<span className="inline-flex items-center justify-center w-5 h-5 rounded-full overflow-hidden bg-default-100 dark:bg-hk-ink-100/8 shrink-0">
														<Avatar
															className="w-full h-full object-cover"
															src={c.sellerAvatarUrl}
															name={sellerName}
															alt=""
															entity="seller"
															fallback="empty"
														/>
													</span>
													<span className="truncate min-w-0 group-hover:underline">
														{sellerName}
													</span>
													{storeView?.labelText ? (
														<span className="shrink-0">
															{storeView.labelText}
														</span>
													) : null}
												</span>
											)
										) : (
											<span className="inline-flex items-center gap-1.5 text-xs text-foreground-soft dark:text-hk-ink-100/70 no-underline max-w-full min-w-0 mb-0.5">
												<span className="inline-flex items-center justify-center w-5 h-5 rounded-full overflow-hidden shrink-0 bg-hkui-primary text-hkui-primary-foreground dark:bg-hk-ink-300/34 dark:text-[#f5e9c3] font-display text-[0.6875rem] font-bold leading-none">
													日
												</span>
												<span className="truncate min-w-0 group-hover:underline">
													Hawkr · 全平台券
												</span>
											</span>
										)
									}
									aside={
										<>
											<span
												className={`text-xs font-semibold px-2.5 py-0.5 rounded-full ${statusColor}`}
											>
												{status === "used"
													? "已使用"
													: status === "expired"
														? "已過期"
														: "可使用"}
											</span>
											{isUsed ? (
												<span className="text-sm text-foreground-soft dark:text-hk-ink-100/55">
													查看詳情
												</span>
											) : (
												<Link
													href="/market/products"
													className="text-sm font-semibold text-hkui-primary dark:text-hk-ink-200 no-underline hover:text-hkui-primary-700 dark:hover:text-hk-ink-100 hover:underline"
												>
													去使用
												</Link>
											)}
										</>
									}
								/>
							);
						})}
					</ul>
				)}
			</SellerPageShell>
		</div>
	);
}
