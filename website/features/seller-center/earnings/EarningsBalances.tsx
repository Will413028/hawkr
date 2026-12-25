"use client";

import { EarningsHoldReason } from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import type {
	EarningsBalance,
	PendingAmount,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { paymentEarningsHoldReason } from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import { Card } from "@/components/ui/Card";
import { useEarningsBalances } from "@/lib/hooks/useSellerEarnings";
import { optionalText, useUiText } from "@/lib/i18n/ui-text";
import LoadFailure from "./LoadFailure";
import { amountText, isPositive } from "./money";

export default function EarningsBalances({ storeId }: { storeId: string }) {
	const t = useTranslations("sellerCenter.earnings");
	const { data, loading, error, refetch } = useEarningsBalances(storeId);

	return (
		<section aria-label={t("balances.label")} className="flex flex-col gap-3">
			{error ? (
				<Card className="p-5">
					<LoadFailure onRetry={() => void refetch()} />
				</Card>
			) : loading || !data ? (
				<p className="m-0 text-sm text-hk-muted">{t("loading")}</p>
			) : (
				<>
					{data.balances.length === 0 && data.unknownOrderCount === 0 ? (
						<p className="m-0 text-sm text-hk-muted">{t("empty")}</p>
					) : null}
					{data.balances.map((balance) => (
						<BalanceGroup
							key={balance.processingAmount?.currencyCode}
							balance={balance}
						/>
					))}
					{data.unknownOrderCount > 0 ? (
						<p className="m-0 text-sm text-hk-muted">
							{t("balances.unknownOrders", { count: data.unknownOrderCount })}
						</p>
					) : null}
				</>
			)}
		</section>
	);
}

function BalanceGroup({ balance }: { balance: EarningsBalance }) {
	const t = useTranslations("sellerCenter.earnings.balances");
	const reasons = balance.pendingAmounts.filter((part) =>
		isPositive(part.amount),
	);
	return (
		<div
			data-testid={`earnings-balance-${balance.processingAmount?.currencyCode}`}
			className="grid grid-cols-[repeat(auto-fit,minmax(200px,1fr))] gap-3"
		>
			<BalanceCard
				label={t("processing")}
				amount={amountText(balance.processingAmount)}
				note={t("processingNote")}
			/>
			<BalanceCard
				label={t("pending")}
				amount={amountText(balance.pendingAmount)}
			>
				{reasons.map((part) => (
					<PendingReason key={part.holdReason} part={part} />
				))}
			</BalanceCard>
			{isPositive(balance.heldAmount) ? (
				<BalanceCard
					label={t("held")}
					amount={amountText(balance.heldAmount)}
					note={t("heldNote")}
				/>
			) : null}
			{isPositive(balance.owedBackAmount) ? (
				<BalanceCard
					label={t("owedBack")}
					amount={amountText(balance.owedBackAmount)}
					note={t("owedBackNote")}
				/>
			) : null}
		</div>
	);
}

function PendingReason({ part }: { part: PendingAmount }) {
	const ut = useUiText();
	const reason =
		part.holdReason === EarningsHoldReason.UNSPECIFIED
			? undefined
			: optionalText(ut, paymentEarningsHoldReason(part.holdReason));
	if (!reason) return null;
	return (
		<p className="m-0 flex justify-between gap-3 text-sm text-hk-muted">
			<span>{reason}</span>
			<span className="shrink-0 tabular-nums">{amountText(part.amount)}</span>
		</p>
	);
}

function BalanceCard({
	label,
	amount,
	note,
	children,
}: {
	label: string;
	amount: string;
	note?: string;
	children?: React.ReactNode;
}) {
	return (
		<Card className="flex flex-col gap-1 p-4">
			<h2 className="m-0 text-sm font-bold">{label}</h2>
			<strong className="text-2xl tabular-nums">{amount}</strong>
			{note ? <p className="m-0 text-sm text-hk-muted">{note}</p> : null}
			{children}
		</Card>
	);
}
