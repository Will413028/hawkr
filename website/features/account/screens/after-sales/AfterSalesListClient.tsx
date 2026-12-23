"use client";

import { timestampDate } from "@bufbuild/protobuf/wkt";
import { useTranslations } from "next-intl";
import EmptyStatePanel from "@/components/shared/EmptyStatePanel";
import Link from "@/components/shared/Link";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import Button from "@/components/ui/Button";
import {
	afterSaleStatusText,
	afterSaleTypeKey,
} from "@/features/after-sales/presentation";
import { formatOrderTime } from "@/features/orders/components/orderPresentation";
import { actionErrorText } from "@/lib/connect/error-text";
import { formatTaipeiDate } from "@/lib/date/taipei";
import { useBuyerAfterSaleList } from "@/lib/hooks/useAfterSales";
import { useDefaultErrorText, useUiText } from "@/lib/i18n/ui-text";
import { storeCardView } from "@/lib/seller/storeCardView";
import { useStoreCardText } from "@/lib/seller/useStoreCardViews";

export default function AfterSalesListClient() {
	const t = useTranslations("afterSales");
	const ut = useUiText();
	const defaults = useDefaultErrorText();
	const storeText = useStoreCardText();
	const list = useBuyerAfterSaleList();

	return (
		<div className="orders-page">
			<SellerPageShell title={t("title")}>
				{list.error ? (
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
				) : null}
				{list.loading ? (
					<p className="text-sm text-foreground-soft">{t("loading")}</p>
				) : list.entries.length === 0 && !list.error ? (
					<EmptyStatePanel
						icon="paper"
						title={t("listEmpty")}
						description={t("listEmptyHint")}
					/>
				) : (
					<ul className="m-0 flex list-none flex-col gap-3 p-0">
						{list.entries.map(({ summary, store }) => {
							if (!summary) return null;
							const card = storeCardView(store, storeText);
							return (
								<li key={summary.id}>
									<Link
										href={`/account/after-sales/${summary.id}`}
										className="flex flex-col gap-2 rounded-hkui-lg border border-divider bg-content1 p-4 text-inherit no-underline hover:border-hkui-primary-200"
									>
										<span className="flex items-center justify-between gap-3">
											<strong className="truncate text-base">
												{card?.name}
											</strong>
											<span className="shrink-0 rounded-full bg-default-100 px-2.5 py-1 text-xs font-semibold">
												{afterSaleStatusText(ut, summary, "buyer")}
											</span>
										</span>
										<span className="text-sm">
											{t(afterSaleTypeKey(summary.type))}
										</span>
										<span className="text-xs text-foreground-soft">
											{summary.createdAt
												? formatTaipeiDate(timestampDate(summary.createdAt))
												: ""}{" "}
											· {summary.orderNo}
										</span>
										{summary.nextDueAt ? (
											<span className="text-xs text-foreground-soft">
												{t("nextDeadline", {
													time: formatOrderTime(summary.nextDueAt),
												})}
											</span>
										) : null}
									</Link>
								</li>
							);
						})}
					</ul>
				)}
				{list.hasMore ? (
					<div className="flex justify-center">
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
			</SellerPageShell>
		</div>
	);
}
