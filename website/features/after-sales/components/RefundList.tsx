"use client";

import type {
	OrderRefund,
	SellerRefund,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { useTranslations } from "next-intl";
import {
	formatOrderMoney,
	refundDetailText,
} from "@/features/orders/components/orderPresentation";
import { useUiText } from "@/lib/i18n/ui-text";

export default function RefundList({
	refunds,
	sellerRefunds = [],
}: {
	refunds: readonly OrderRefund[];
	sellerRefunds?: readonly SellerRefund[];
}) {
	const t = useTranslations("afterSales");
	const ut = useUiText();
	if (refunds.length === 0 && sellerRefunds.length === 0) return null;
	return (
		<section className="rounded-hkui-lg border border-divider bg-content1 p-4">
			<h2 className="m-0 mb-2 text-base font-semibold">{t("refundsTitle")}</h2>
			<ul className="m-0 flex list-none flex-col gap-1 p-0 text-sm">
				{refunds.map((refund, index) => (
					// biome-ignore lint/suspicious/noArrayIndexKey: refunds carry no id and are never reordered
					<li key={index}>{refundDetailText(ut, refund)}</li>
				))}
			</ul>
			{sellerRefunds.length > 0 ? (
				<ul className="m-0 mt-2 flex list-none flex-col gap-1 border-t border-divider p-0 pt-2 text-sm text-hk-muted">
					{sellerRefunds.map((entry) => (
						<li key={entry.id} className="break-words">
							{t("sellerRefundNote", {
								amount: formatOrderMoney(entry.amount),
								reason: entry.reason,
							})}
						</li>
					))}
				</ul>
			) : null}
		</section>
	);
}
