"use client";

import type {
	OrderRefund,
	SellerRefund,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { useTranslations } from "next-intl";
import { refundLines } from "@/features/orders/components/orderPresentation";
import { useUiText } from "@/lib/i18n/ui-text";
import { refundsNotFromSeller } from "@/lib/orders/after-sale";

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
	const entries = [
		...refundsNotFromSeller(refunds, sellerRefunds).map((refund) =>
			refundLines(ut, refund, ""),
		),
		...sellerRefunds.map((entry) =>
			refundLines(ut, entry.refund, entry.reason),
		),
	];
	return (
		<section className="rounded-hkui-lg border border-divider bg-content1 p-4">
			<h2 className="m-0 mb-2 text-base font-semibold">{t("refundsTitle")}</h2>
			<ul className="m-0 flex list-none flex-col gap-2 p-0 text-sm">
				{entries.map((lines, index) => (
					// biome-ignore lint/suspicious/noArrayIndexKey: refunds carry no id and are never reordered
					<li key={index} className="flex flex-col break-words">
						{lines.map((line) => (
							<span key={line}>{line}</span>
						))}
					</li>
				))}
			</ul>
		</section>
	);
}
