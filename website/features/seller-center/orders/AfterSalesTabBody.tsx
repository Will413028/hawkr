"use client";

import {
	orderingAfterSaleSellerEmpty,
	orderingAfterSaleSellerHandleAction,
} from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import { ScrollableTableRegion } from "@/components/shared/ScrollableTableRegion";
import Button from "@/components/ui/Button";
import {
	afterSaleStatusText,
	afterSaleTypeKey,
} from "@/features/after-sales/presentation";
import { actionErrorText } from "@/lib/connect/error-text";
import type { useSellerAfterSaleList } from "@/lib/hooks/useAfterSales";
import { useDefaultErrorText, useUiText } from "@/lib/i18n/ui-text";
import { awaitsSellerReply, daysLeft } from "@/lib/orders/after-sale";

export function AfterSalesTabBody({
	list,
	openDetail,
}: {
	list: ReturnType<typeof useSellerAfterSaleList>;
	openDetail: (orderNo: string) => void;
}) {
	const t = useTranslations("afterSales");
	const tOrders = useTranslations("sellerOrders");
	const ut = useUiText();
	const defaults = useDefaultErrorText();
	const now = Date.now();

	const failed = list.error ? (
		<div role="alert" className="flex flex-wrap items-center gap-3">
			<span className="text-sm text-danger-700">
				{actionErrorText(list.error, defaults)}
			</span>
			<Button
				size="sm"
				variant="bordered"
				color="default"
				onClick={() => void list.retry()}
			>
				{t("retry")}
			</Button>
		</div>
	) : null;

	if (failed && list.entries.length === 0) return failed;

	return (
		<div className="seller-orders__card">
			{failed}
			<ScrollableTableRegion label={t("sellerTableLabel")}>
				<table className="seller-orders__table">
					<thead>
						<tr>
							<th>{t("columnOrder")}</th>
							<th>{t("columnBuyer")}</th>
							<th>{t("columnType")}</th>
							<th className="is-center">{t("columnStatus")}</th>
							<th>{t("columnDue")}</th>
							<th className="is-center">{t("columnActions")}</th>
						</tr>
					</thead>
					<tbody>
						{list.loading ? (
							<tr>
								<td colSpan={6} className="seller-orders__empty">
									{t("loading")}
								</td>
							</tr>
						) : list.entries.length === 0 ? (
							<tr>
								<td colSpan={6} className="seller-orders__empty">
									{ut(orderingAfterSaleSellerEmpty())}
								</td>
							</tr>
						) : (
							list.entries.map(({ summary, buyer }) =>
								summary ? (
									<tr key={summary.id} className="seller-orders__row">
										<td>
											<strong className="seller-orders__order-no">
												{summary.orderNo}
											</strong>
										</td>
										<td>
											{buyer?.deleted
												? tOrders("deletedBuyer")
												: buyer?.displayName.trim() || "—"}
										</td>
										<td>{t(afterSaleTypeKey(summary.type))}</td>
										<td className="is-center">
											{afterSaleStatusText(ut, summary, "seller")}
										</td>
										<td>
											{awaitsSellerReply(summary) && summary.nextDueAt
												? t("daysLeft", {
														days: daysLeft(summary.nextDueAt, now),
													})
												: "—"}
										</td>
										<td className="is-center">
											<button
												type="button"
												className="seller-orders__action"
												onClick={() => openDetail(summary.orderNo)}
											>
												{ut(orderingAfterSaleSellerHandleAction())}
											</button>
										</td>
									</tr>
								) : null,
							)
						)}
					</tbody>
				</table>
			</ScrollableTableRegion>
			{list.hasMore ? (
				<div className="seller-orders__more">
					<Button
						variant="bordered"
						color="default"
						size="sm"
						onClick={() => void list.loadMore()}
						isLoading={list.loadingMore}
						loadingLabel={t("loadingMore")}
					>
						{t("loadMore")}
					</Button>
				</div>
			) : null}
		</div>
	);
}
