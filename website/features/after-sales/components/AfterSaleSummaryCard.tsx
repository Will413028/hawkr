"use client";

import type { AfterSale } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { useTranslations } from "next-intl";
import Link from "@/components/shared/Link";
import {
	afterSaleStatusText,
	afterSaleTypeKey,
} from "@/features/after-sales/presentation";
import { formatOrderTime } from "@/features/orders/components/orderPresentation";
import { useUiText } from "@/lib/i18n/ui-text";
import { isOpenAfterSale } from "@/lib/orders/after-sale";

export default function AfterSaleSummaryCard({ entry }: { entry: AfterSale }) {
	const t = useTranslations("afterSales");
	const ut = useUiText();
	return (
		<section className="flex flex-wrap items-center justify-between gap-3 rounded-hkui-lg border border-divider bg-content1 p-4">
			<div className="flex min-w-0 flex-col gap-1 text-sm">
				<strong>
					{t(afterSaleTypeKey(entry.type))} ·{" "}
					{afterSaleStatusText(ut, entry, "buyer")}
				</strong>
				{isOpenAfterSale(entry) && entry.nextDueAt ? (
					<span className="text-hk-muted">
						{t("nextDeadline", { time: formatOrderTime(entry.nextDueAt) })}
					</span>
				) : null}
			</div>
			<Link
				href={`/account/after-sales/${entry.id}`}
				className="text-sm font-semibold"
			>
				{t("view")}
			</Link>
		</section>
	);
}
