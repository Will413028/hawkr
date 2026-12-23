"use client";

import { formatMoney } from "@hawkr/api/proto/money";
import { useTranslations } from "next-intl";
import type * as React from "react";
import type { CouponItem } from "@/lib/coupons/repo";
import { cn } from "@/lib/utils/cn";

function foldOf(percent: number): number {
	const rest = 100 - percent;
	return rest % 10 === 0 ? rest / 10 : rest;
}

export default function CouponTicket({
	coupon,
	dimmed = false,
	compact = false,
	storeLine,
	expiry,
	aside,
	className,
}: {
	coupon: CouponItem;
	dimmed?: boolean;
	compact?: boolean;
	storeLine?: React.ReactNode;
	expiry?: string;
	aside?: React.ReactNode;
	className?: string;
}) {
	const t = useTranslations("coupons");
	const kind =
		coupon.kind === "percent" || coupon.type === "percent" ? "percent" : "cash";
	const percent = Math.round(coupon.value ?? 0);
	const amountLabel =
		kind === "percent"
			? percent
				? t("percentOff", { fold: foldOf(percent), percent })
				: t("percentFallback")
			: coupon.cashMoney
				? t("cashOff", { amount: formatMoney(coupon.cashMoney) })
				: t("cashFallback");
	const maxDiscount =
		kind === "percent" && coupon.maxDiscountMoney && coupon.maxDiscountAmount
			? t("maxDiscount", { amount: formatMoney(coupon.maxDiscountMoney) })
			: "";
	const threshold =
		coupon.thresholdMoney && coupon.min_spend
			? t("threshold", { amount: formatMoney(coupon.thresholdMoney) })
			: "";
	const badgeColor = dimmed
		? "bg-default-100 text-default-600 dark:bg-hk-ink-100/8 dark:text-hk-ink-100/60"
		: kind === "cash"
			? "bg-hkui-primary-50 text-hkui-primary-700 dark:bg-hk-ink-300/18 dark:text-hk-ink-200"
			: "bg-warning-50 text-warning-700 dark:bg-[#f1cd70]/16 dark:text-[#f1cd70]";
	const detail =
		"text-xs text-foreground-soft dark:text-hk-ink-100/70 truncate";

	return (
		<li
			className={cn(
				"grid gap-4 items-center bg-content1 dark:bg-white/4 border border-divider dark:border-[#f5dea5]/14 rounded-hkui-lg p-4 transition-colors hover:border-hkui-primary-200",
				compact
					? "grid-cols-[96px_1fr] [grid-template-areas:'badge_info'_'badge_aside']"
					: "grid-cols-[112px_1fr_auto] [grid-template-areas:'badge_info_aside'] max-[600px]:grid-cols-[96px_1fr] max-[600px]:[grid-template-areas:'badge_info'_'badge_aside']",
				dimmed && "opacity-60",
				className,
			)}
		>
			<div
				className={cn(
					"[grid-area:badge] flex flex-col items-center justify-center gap-1 h-22 rounded-hkui-md py-2 px-3 text-center",
					compact ? "w-24" : "w-28 max-[600px]:w-24 max-[600px]:h-20",
					badgeColor,
				)}
			>
				<span className="font-display text-lg font-bold tracking-[-0.02em] leading-[1.1]">
					{amountLabel}
				</span>
				<span className="text-xs font-semibold opacity-90">
					{kind === "percent" ? t("percentType") : t("cashType")}
				</span>
			</div>

			<div className="[grid-area:info] flex flex-col gap-0.5 min-w-0">
				{storeLine}
				<strong className="text-base font-bold text-foreground dark:text-[#f5e9c3] truncate">
					{coupon.name}
				</strong>
				{maxDiscount ? <span className={detail}>{maxDiscount}</span> : null}
				{threshold ? <span className={detail}>{threshold}</span> : null}
				{coupon.memberOnly ? (
					<span className={detail}>{t("memberOnly")}</span>
				) : null}
				{expiry ? <span className={detail}>{expiry}</span> : null}
			</div>

			<div
				className={cn(
					"[grid-area:aside] flex items-center gap-2 shrink-0 justify-end",
					!compact &&
						"flex-col items-end max-[600px]:flex-row max-[600px]:items-center",
				)}
			>
				{aside}
			</div>
		</li>
	);
}
