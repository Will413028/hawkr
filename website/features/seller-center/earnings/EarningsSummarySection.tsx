"use client";

import type { EarningsSummary } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { useLocale, useTranslations } from "next-intl";
import { Card } from "@/components/ui/Card";
import { Input } from "@/components/ui/Input";
import { useEarningsSummary } from "@/lib/hooks/useSellerEarnings";
import LoadFailure from "./LoadFailure";
import { amountText, deductedAmountText, signedAmountText } from "./money";

export interface YearMonth {
	year: number;
	month: number;
}

function monthValue({ year, month }: YearMonth): string {
	return `${year}-${String(month).padStart(2, "0")}`;
}

function parseMonthValue(value: string): YearMonth | null {
	const match = /^(\d{4})-(\d{2})$/.exec(value);
	if (!match) return null;
	const year = Number(match[1]);
	const month = Number(match[2]);
	return year >= 1 && month >= 1 && month <= 12 ? { year, month } : null;
}

export default function EarningsSummarySection({
	storeId,
	value,
	latest,
	onChange,
}: {
	storeId: string;
	value: YearMonth;
	latest: YearMonth;
	onChange: (next: YearMonth) => void;
}) {
	const t = useTranslations("sellerCenter.earnings");
	const locale = useLocale();
	const { data, loading, error, refetch } = useEarningsSummary(
		storeId,
		value.year,
		value.month,
	);
	const monthName = new Intl.DateTimeFormat(locale, {
		year: "numeric",
		month: "long",
		timeZone: "UTC",
	}).format(Date.UTC(value.year, value.month - 1, 1));

	return (
		<Card className="flex flex-col gap-3 p-5">
			<div className="flex flex-wrap items-end justify-between gap-3">
				<h2 className="m-0 text-base font-bold">
					{t("summary.title", { month: monthName })}
				</h2>
				<div className="w-48">
					<Input
						type="month"
						label={t("summary.month")}
						value={monthValue(value)}
						max={monthValue(latest)}
						onChange={(event) => {
							const next = parseMonthValue(event.target.value);
							if (next) onChange(next);
						}}
					/>
				</div>
			</div>
			{error ? (
				<LoadFailure onRetry={() => void refetch()} />
			) : loading || !data ? (
				<p className="m-0 text-sm text-hk-muted">{t("loading")}</p>
			) : data.summaries.length === 0 ? (
				<p className="m-0 text-sm text-hk-muted">{t("empty")}</p>
			) : (
				data.summaries.map((summary) => (
					<SummaryList
						key={summary.netAmount?.currencyCode}
						summary={summary}
					/>
				))
			)}
		</Card>
	);
}

function SummaryList({ summary }: { summary: EarningsSummary }) {
	const t = useTranslations("sellerCenter.earnings.summary");
	const lines = [
		["orderPayment", amountText(summary.orderPaymentAmount)],
		["fee", deductedAmountText(summary.feeAmount)],
		["refund", signedAmountText(summary.refundAmount)],
		["dispute", signedAmountText(summary.disputeAmount)],
		["platform", signedAmountText(summary.platformCoveredAmount)],
		["net", amountText(summary.netAmount)],
		["transferred", amountText(summary.transferredAmount)],
	] as const;
	return (
		<dl
			data-testid={`earnings-summary-${summary.netAmount?.currencyCode}`}
			className="m-0 flex flex-col gap-1"
		>
			{lines.map(([key, amount]) => (
				<div key={key} className="flex justify-between gap-3 text-sm">
					<dt>{t(key)}</dt>
					<dd className="m-0 font-bold tabular-nums">{amount}</dd>
				</div>
			))}
		</dl>
	);
}
