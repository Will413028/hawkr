"use client";

import { skipToken, useInfiniteQuery } from "@tanstack/react-query";
import { useTranslations } from "next-intl";
import * as React from "react";
import AuthGateWaitModal from "@/components/shared/AuthGateWaitModal";
import Button from "@/components/ui/Button";
import { Dialog } from "@/components/ui/Dialog";
import { useAuth } from "@/lib/auth/context";
import { type CouponItem, fetchClaimableCampaigns } from "@/lib/coupons/repo";
import { formatTaipeiDate } from "@/lib/date/taipei";
import { useQueryIdentity } from "@/lib/hooks/useQueryIdentity";
import { queryKeys } from "@/lib/query/keys";
import { cn } from "@/lib/utils/cn";
import CouponTicket from "./CouponTicket";
import { useClaimCoupon } from "./useClaimCoupon";

const PRODUCT_PREVIEW_COUNT = 2;

type Layout = "storefront" | "product" | "account";

export default function ClaimableCoupons({
	storeId,
	layout,
}: {
	storeId?: string;
	layout: Layout;
}) {
	const t = useTranslations("coupons");
	const { status } = useAuth();
	const identity = useQueryIdentity();
	const [showAll, setShowAll] = React.useState(false);
	const query = useInfiniteQuery({
		queryKey: queryKeys.buyer.claimableCoupons(identity, {
			storeId: storeId ?? "",
		}),
		queryFn:
			status === "unknown"
				? skipToken
				: ({ pageParam }: { pageParam: string }) =>
						fetchClaimableCampaigns({
							storeId,
							pageSize: 50,
							pageToken: pageParam,
						}),
		initialPageParam: "",
		getNextPageParam: (page) => page.nextPageToken || undefined,
	});
	const { claim, claimed, pendingId, failure, authWaiting } = useClaimCoupon();

	const pages = query.data?.pages ?? [];
	const listed = pages.flatMap((page) => page.items);
	const listedIds = new Set(listed.map((item) => item.templateId));
	const claimedIds = new Set(claimed.map((item) => item.templateId));
	const unlisted = claimed.filter((item) => !listedIds.has(item.templateId));
	const items = [...unlisted, ...listed];
	const firstBatch = [...unlisted, ...(pages[0]?.items ?? [])];

	const loadMore = query.hasNextPage ? (
		<div className="flex justify-center">
			<Button
				type="button"
				variant="bordered"
				size="sm"
				isLoading={query.isFetchingNextPage}
				loadingLabel={t("loadingMore")}
				onClick={() => void query.fetchNextPage()}
			>
				{t("loadMore")}
			</Button>
		</div>
	) : null;

	const ticket = (coupon: CouponItem, compact: boolean, rail = compact) => {
		const campaignId = coupon.templateId ?? coupon.id;
		const done = claimedIds.has(campaignId);
		const date = formatTaipeiDate(coupon.expires_at);
		return (
			<CouponTicket
				key={campaignId}
				coupon={coupon}
				compact={compact}
				className={
					rail ? "w-[300px] max-w-[85vw] shrink-0 snap-start" : undefined
				}
				expiry={date ? t("until", { date }) : ""}
				storeLine={
					<span className="text-xs text-foreground-soft dark:text-hk-ink-100/70 truncate">
						{coupon.hasStore ? coupon.sellerName : t("platform")}
					</span>
				}
				aside={
					<Button
						type="button"
						size="sm"
						variant={done ? "bordered" : "solid"}
						disabled={done || pendingId !== null || authWaiting}
						isLoading={pendingId === campaignId}
						loadingLabel={t("claiming")}
						onClick={() => claim(coupon)}
					>
						{done ? t("claimed") : t("claim")}
					</Button>
				}
			/>
		);
	};

	const notices = (
		<>
			<AuthGateWaitModal open={authWaiting} />
			{claimed.length > 0 ? (
				<p className="m-0 text-sm font-semibold text-success-700" role="status">
					{t("claimedMessage")}
				</p>
			) : null}
			{failure ? (
				<p className="m-0 text-sm font-semibold text-danger-700" role="alert">
					{t("claimFailed", { name: failure.name, reason: failure.reason })}
				</p>
			) : null}
		</>
	);

	if (layout === "account") {
		return (
			<div className="flex flex-col gap-3">
				{notices}
				{query.isError && items.length === 0 ? (
					<div className="flex items-center gap-3" role="alert">
						<span className="text-sm font-semibold text-danger-700">
							{t("claimableFailed")}
						</span>
						<Button
							type="button"
							size="sm"
							variant="bordered"
							onClick={() => void query.refetch()}
						>
							{t("retry")}
						</Button>
					</div>
				) : items.length > 0 ? (
					<ul className="flex flex-col gap-3 m-0 p-0 list-none">
						{items.map((coupon) => ticket(coupon, false))}
					</ul>
				) : query.hasNextPage ? null : query.isPending ? (
					<p className="text-foreground-soft text-sm">{t("loading")}</p>
				) : (
					<div className="flex flex-col items-center justify-center gap-3 py-8 px-5 text-center text-foreground-soft">
						<p className="text-base font-extrabold text-foreground">
							{t("claimableEmptyTitle")}
						</p>
						<p className="max-w-[32ch] text-sm leading-relaxed">
							{t("claimableEmptyHint")}
						</p>
					</div>
				)}
				{query.isFetchNextPageError ? (
					<p className="m-0 text-sm font-semibold text-danger-700" role="alert">
						{t("claimableFailed")}
					</p>
				) : null}
				{loadMore}
			</div>
		);
	}

	if (items.length === 0 && !failure && !query.hasNextPage) {
		return <AuthGateWaitModal open={authWaiting} />;
	}

	const product = layout === "product";
	const visible = product
		? firstBatch.slice(0, PRODUCT_PREVIEW_COUNT)
		: firstBatch;
	const hasMore = query.hasNextPage || items.length > visible.length;

	return (
		<section
			className={cn("flex flex-col gap-3 min-w-0", !product && "my-4")}
			aria-label={t("storefrontHeading")}
		>
			<div className="flex items-center justify-between gap-3">
				<h2 className="m-0 text-[0.9375rem] font-bold text-hk-ink-800 dark:text-[#f5e9c3]">
					{t("storefrontHeading")}
				</h2>
				{hasMore ? (
					<Button
						type="button"
						variant="light"
						size="sm"
						onClick={() => setShowAll(true)}
					>
						{t("viewAll")}
					</Button>
				) : null}
			</div>
			<ul className="flex gap-3 overflow-x-auto snap-x m-0 p-0 pb-1 list-none">
				{visible.map((coupon) => ticket(coupon, true))}
			</ul>
			{showAll ? (
				<Dialog open onClose={() => setShowAll(false)} title={t("allTitle")}>
					<div className="flex flex-col gap-3">
						{notices}
						<ul className="flex flex-col gap-3 m-0 p-0 list-none">
							{items.map((coupon) => ticket(coupon, true, false))}
						</ul>
						{query.isFetchNextPageError ? (
							<p
								className="m-0 text-sm font-semibold text-danger-700"
								role="alert"
							>
								{t("claimableFailed")}
							</p>
						) : null}
						{loadMore}
					</div>
				</Dialog>
			) : (
				notices
			)}
		</section>
	);
}
