"use client";

import type { Timestamp } from "@bufbuild/protobuf/wkt";
import type { OrderAmounts } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { useTranslations } from "next-intl";
import { minorNumber } from "@/lib/money/minor-units";
import { formatOrderMoney, formatOrderTime } from "./orderPresentation";

export default function OrderAmountSummary({
	amounts,
	paidAt,
}: {
	amounts?: OrderAmounts;
	paidAt?: Timestamp;
}) {
	const t = useTranslations("orders.amounts");
	if (!amounts) return null;
	const discounted =
		amounts.discountAmount !== undefined &&
		minorNumber(amounts.discountAmount) > 0;

	return (
		<section className="bg-content1 border border-divider rounded-hkui-lg p-5">
			<h2 className="text-base font-semibold mb-3">{t("title")}</h2>
			<dl className="flex flex-col gap-1 m-0">
				<div className="flex justify-between text-sm">
					<dt>{t("subtotal")}</dt>
					<dd>{formatOrderMoney(amounts.itemsSubtotal)}</dd>
				</div>
				<div className="flex justify-between text-sm">
					<dt>{t("shippingFee")}</dt>
					<dd>{formatOrderMoney(amounts.shippingFee)}</dd>
				</div>
				{discounted ? (
					<div className="flex justify-between text-sm">
						<dt>{t("discount")}</dt>
						<dd>− {formatOrderMoney(amounts.discountAmount)}</dd>
					</div>
				) : null}
				<div className="border-t border-divider pt-2 mt-2 text-base font-bold text-hk-primary flex justify-between">
					<dt>{t("payable")}</dt>
					<dd>{formatOrderMoney(amounts.payableAmount)}</dd>
				</div>
			</dl>
			{paidAt ? (
				<p className="m-0 mt-3 text-[0.8125rem] text-hk-muted">
					{t("paidAt", { time: formatOrderTime(paidAt) })}
				</p>
			) : null}
		</section>
	);
}
