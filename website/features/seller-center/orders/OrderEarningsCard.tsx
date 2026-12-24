"use client";

import { errorText } from "@hawkr/api/connect/errors";
import type { OrderStatus } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { PaymentDisputeStatus } from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import type { OrderDispute } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	formatMoney,
	minorToMoney,
	moneyToMinor,
} from "@hawkr/api/proto/money";
import { paymentEarningsHoldReason } from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import Button from "@/components/ui/Button";
import { useSellerOrderEarnings } from "@/lib/hooks/useSellerOrders";
import {
	optionalText,
	useDefaultErrorText,
	useUiText,
} from "@/lib/i18n/ui-text";

type Translate = ReturnType<typeof useTranslations<"sellerOrders.earnings">>;

function disputeLine(t: Translate, dispute: OrderDispute): string | null {
	if (dispute.platformAbsorbed) return t("disputeAbsorbed");
	const amount = dispute.amount ? formatMoney(dispute.amount) : null;
	switch (dispute.status) {
		case PaymentDisputeStatus.WON:
			return t("disputeWon");
		case PaymentDisputeStatus.OPEN:
			return amount ? t("disputeOpen", { amount }) : t("disputePending");
		case PaymentDisputeStatus.LOST:
			return amount ? t("disputeLost", { amount }) : t("disputePending");
		default:
			return null;
	}
}

function keyed(lines: string[]) {
	const seen = new Map<string, number>();
	return lines.map((text) => {
		const count = seen.get(text) ?? 0;
		seen.set(text, count + 1);
		return { key: `${text}#${count}`, text };
	});
}

export default function OrderEarningsCard({
	orderNo,
	status,
}: {
	orderNo: string;
	status: OrderStatus;
}) {
	const t = useTranslations("sellerOrders.earnings");
	const ut = useUiText();
	const defaults = useDefaultErrorText();
	const { earnings, loading, error, retry } = useSellerOrderEarnings(
		orderNo,
		status,
	);

	let body: React.ReactNode = null;
	if (error) {
		body = (
			<div role="alert" className="flex flex-col items-start gap-2">
				<strong className="text-sm">{t("failed")}</strong>
				<span className="text-sm">{errorText(error, defaults)}</span>
				<Button
					size="sm"
					variant="bordered"
					color="default"
					onClick={() => void retry()}
				>
					{t("retry")}
				</Button>
			</div>
		);
	} else if (loading) {
		body = <p className="m-0 text-sm text-hk-muted">{t("loading")}</p>;
	} else if (earnings) {
		const { netAmount, outstandingAmount } = earnings;
		const reason = optionalText(
			ut,
			paymentEarningsHoldReason(earnings.holdReason),
		);
		const amountUnknown = Boolean(reason) && !outstandingAmount;
		const expected =
			netAmount && !amountUnknown
				? moneyToMinor(netAmount) +
					(outstandingAmount ? moneyToMinor(outstandingAmount) : BigInt(0))
				: undefined;
		const lines = [
			netAmount && expected !== undefined && expected > BigInt(0)
				? t("expected", {
						amount: formatMoney(minorToMoney(netAmount.currencyCode, expected)),
					})
				: null,
			outstandingAmount &&
			moneyToMinor(outstandingAmount) > BigInt(0) &&
			moneyToMinor(outstandingAmount) !== expected
				? t("outstanding", { amount: formatMoney(outstandingAmount) })
				: null,
			outstandingAmount && moneyToMinor(outstandingAmount) < BigInt(0)
				? t("toRecover", {
						amount: formatMoney(
							minorToMoney(
								outstandingAmount.currencyCode,
								-moneyToMinor(outstandingAmount),
							),
						),
					})
				: null,
			reason ?? null,
			...earnings.disputes.map((d) => disputeLine(t, d)),
		].filter((line) => line !== null);
		if (lines.length > 0) {
			body = (
				<div className="flex flex-col gap-1">
					{keyed(lines).map(({ key, text }) => (
						<p key={key} className="m-0 text-sm">
							{text}
						</p>
					))}
				</div>
			);
		}
	}

	if (!body) return null;
	return (
		<section className="bg-content1 border border-divider rounded-hkui-lg p-5">
			<h2 className="text-base font-semibold mb-3">{t("title")}</h2>
			{body}
		</section>
	);
}
