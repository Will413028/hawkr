"use client";

import { errorText } from "@hawkr/api/connect/errors";
import type { SellerPublicationListItem } from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import { useLocale, useTranslations } from "next-intl";
import Link from "@/components/shared/Link";
import { ScrollableTableRegion } from "@/components/shared/ScrollableTableRegion";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import { TruckSpinner } from "@/components/shared/TruckSpinner";
import Button from "@/components/ui/Button";
import { unitLabel } from "@/features/procurement-assistant/unit-label";
import { useSellerRfqList } from "@/lib/hooks/useSellerRfqs";
import { useDefaultErrorText, useUiText } from "@/lib/i18n/ui-text";
import { SellerEmptyState } from "../components/SellerEmptyState";
import {
	SellerMobileDisclosureIcon,
	SellerMobileDisclosureList,
} from "../components/SellerMobileDisclosureList";
import { SellerRfqsSkeletonRows } from "../components/SellerPageSkeletons";
import { calendarDateText, deliveryAreaText, itemTitle } from "./presentation";
import { rfqStatus, rfqStatusText } from "./rfqModel";

const COLUMNS = 6;

function rfqHref(publicationId: string): string {
	return `/seller-center/rfqs/${publicationId}`;
}

export default function SellerRfqsPage() {
	const t = useTranslations("sellerRfqs");
	const locale = useLocale();
	const ut = useUiText();
	const defaults = useDefaultErrorText();
	const list = useSellerRfqList();
	const items = list.data?.pages.flatMap((page) => page.publications) ?? [];
	const loading = list.isPending;
	const firstPageFailed = list.isError && !list.data;

	const rows = items.map((item) => {
		const payload = item.sellerFacingPayload;
		return {
			id: item.publication?.publicationId ?? "",
			title: itemTitle(payload),
			spec: payload?.spec ?? "",
			quantity:
				payload?.quantity === undefined
					? t("notProvided")
					: `${payload.quantity} ${unitLabel(ut, payload.unit)}`,
			area: deliveryAreaText(payload?.deliveryArea, locale) || t("notProvided"),
			deadline: calendarDateText(payload?.responseDeadline),
			status: statusOf(item),
		};
	});

	function statusOf(item: SellerPublicationListItem): string {
		return rfqStatusText(
			ut,
			t,
			rfqStatus({
				acceptance: item.acceptance,
				writeClosedReason: item.writeClosedReason,
				latestStatus: item.latestResponseStatus,
			}),
		);
	}

	const more = list.hasNextPage ? (
		<Button
			variant="bordered"
			color="default"
			onClick={() => void list.fetchNextPage()}
			isLoading={list.isFetchingNextPage}
			loadingLabel={t("loading")}
		>
			{list.isFetchNextPageError ? t("retry") : t("loadMore")}
		</Button>
	) : null;

	return (
		<SellerPageShell
			className="seller-orders"
			title={t("title")}
			subtitle={list.data ? t("loaded", { count: items.length }) : undefined}
			actions={
				<Button
					variant="bordered"
					color="default"
					onClick={() => void list.refetch()}
					disabled={list.isFetching}
				>
					{t("refresh")}
				</Button>
			}
		>
			{list.isError ? (
				<div className="flex flex-wrap items-center gap-3" role="alert">
					<p className="m-0 text-sm text-danger-700">
						{errorText(list.error, defaults)}
					</p>
					{firstPageFailed ? (
						<Button
							variant="bordered"
							color="default"
							onClick={() => void list.refetch()}
						>
							{t("retry")}
						</Button>
					) : null}
				</div>
			) : null}
			{firstPageFailed ? null : (
				<>
					<div className="seller-orders__card seller-orders__desktop-view">
						<ScrollableTableRegion label={t("tableLabel")}>
							<table className="seller-orders__table">
								<thead>
									<tr>
										<th>{t("columns.item")}</th>
										<th>{t("columns.quantity")}</th>
										<th>{t("columns.area")}</th>
										<th>{t("columns.deadline")}</th>
										<th className="is-center">{t("columns.status")}</th>
										<th className="is-center">{t("columns.actions")}</th>
									</tr>
								</thead>
								<tbody>
									{loading ? (
										<SellerRfqsSkeletonRows rows={6} />
									) : rows.length === 0 ? (
										<tr>
											<td colSpan={COLUMNS} className="seller-orders__empty">
												<SellerEmptyState variant="rfqs" seamless />
											</td>
										</tr>
									) : (
										rows.map((row) => (
											<tr key={row.id}>
												<td>
													<strong className="block">{row.title}</strong>
													<span className="block max-w-[18rem] truncate text-hk-muted">
														{row.spec}
													</span>
												</td>
												<td>{row.quantity}</td>
												<td>{row.area}</td>
												<td>{row.deadline}</td>
												<td className="is-center">
													<span className="seller-orders__status">
														{row.status}
													</span>
												</td>
												<td className="is-center">
													<Link href={rfqHref(row.id)}>{t("view")}</Link>
												</td>
											</tr>
										))
									)}
								</tbody>
							</table>
						</ScrollableTableRegion>
						{more ? <div className="seller-orders__more">{more}</div> : null}
					</div>
					<section
						className="seller-orders__mobile-view"
						aria-label={t("listLabel")}
					>
						{loading ? (
							<div className="seller-orders__mobile-loading" role="status">
								<TruckSpinner size={24} label={t("loading")} />
								<span>{t("loading")}</span>
							</div>
						) : rows.length === 0 ? (
							<div className="seller-orders__mobile-empty">
								<SellerEmptyState variant="rfqs" seamless />
							</div>
						) : (
							<SellerMobileDisclosureList
								items={rows}
								getKey={(row) => row.id}
								ariaLabel={t("listLabel")}
								getSummary={(row) => ({
									label: row.title,
									leading: <SellerMobileDisclosureIcon name="message" />,
									title: row.title,
									meta: row.quantity,
									status: (
										<span className="seller-orders__status">{row.status}</span>
									),
								})}
								renderDetails={(row) => (
									<div className="flex flex-col gap-2">
										<span className="text-hk-muted">{row.spec}</span>
										<span>{row.area}</span>
										<span>
											{t("columns.deadline")} {row.deadline}
										</span>
										<Link href={rfqHref(row.id)}>{t("view")}</Link>
									</div>
								)}
							/>
						)}
						{more ? (
							<div className="seller-orders__more seller-orders__mobile-more">
								{more}
							</div>
						) : null}
					</section>
				</>
			)}
		</SellerPageShell>
	);
}
