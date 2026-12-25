"use client";

import { useTranslations } from "next-intl";
import Link from "@/components/shared/Link";
import Button from "@/components/ui/Button";
import { Card } from "@/components/ui/Card";
import {
	SellerMobileDisclosureIcon,
	SellerMobileDisclosureList,
} from "@/features/seller-center/components/SellerMobileDisclosureList";
import LoadFailure from "./LoadFailure";

export interface EarningsRecord {
	id: string;
	label: string;
	detail?: string;
	date: string;
	orderNo: string;
	amount: string;
}

export default function RecordList({
	ariaLabel,
	records,
	loading,
	error,
	moreFailed,
	hasMore,
	loadingMore,
	canOpenOrders,
	onLoadMore,
	onRetry,
}: {
	ariaLabel: string;
	records: EarningsRecord[] | null;
	loading: boolean;
	error: Error | null;
	moreFailed: boolean;
	hasMore: boolean;
	loadingMore: boolean;
	canOpenOrders: boolean;
	onLoadMore: () => void;
	onRetry: () => void;
}) {
	const t = useTranslations("sellerCenter.earnings");

	if (error) {
		return <LoadFailure onRetry={onRetry} />;
	}
	if (loading || records === null) {
		return <p className="m-0 text-sm text-hk-muted">{t("loading")}</p>;
	}
	if (records.length === 0) {
		return <p className="m-0 text-sm text-hk-muted">{t("empty")}</p>;
	}
	return (
		<div className="flex flex-col gap-3">
			<Card className="seller-mobile-disclosure-desktop p-0">
				<ul
					aria-label={ariaLabel}
					className="m-0 flex list-none flex-col divide-y divide-[var(--hkui-border)] p-0"
				>
					{records.map((record) => (
						<li
							key={record.id}
							className="flex items-start justify-between gap-4 px-5 py-3"
						>
							<div className="flex min-w-0 flex-col gap-0.5">
								<strong className="text-sm">{record.label}</strong>
								{record.detail ? (
									<span className="text-sm text-hk-muted">{record.detail}</span>
								) : null}
								<span className="text-xs text-hk-muted">
									{record.date}
									{" · "}
									<OrderNumber
										orderNo={record.orderNo}
										canOpen={canOpenOrders}
									/>
								</span>
							</div>
							<strong className="shrink-0 text-sm tabular-nums">
								{record.amount}
							</strong>
						</li>
					))}
				</ul>
			</Card>
			<SellerMobileDisclosureList
				items={records}
				getKey={recordKey}
				ariaLabel={ariaLabel}
				getSummary={(record) => ({
					label: t("row.mobileLabel", {
						label: record.label,
						orderNo: record.orderNo,
					}),
					leading: <SellerMobileDisclosureIcon name="wallet" />,
					title: record.label,
					meta: record.amount,
					status: record.date,
				})}
				renderDetails={(record) => (
					<>
						<div className="seller-mobile-disclosure__body">
							<div className="seller-mobile-disclosure__detail-row">
								<span>{t("row.orderNumber")}</span>
								<strong>{record.orderNo}</strong>
							</div>
							<div className="seller-mobile-disclosure__detail-row">
								<span>{t("row.date")}</span>
								<span>{record.date}</span>
							</div>
							<div className="seller-mobile-disclosure__detail-row">
								<span>{t("row.amount")}</span>
								<strong>{record.amount}</strong>
							</div>
							{record.detail ? <p className="m-0">{record.detail}</p> : null}
						</div>
						{canOpenOrders ? (
							<div className="seller-mobile-disclosure__actions">
								<Link href={orderHref(record.orderNo)}>
									{t("row.viewOrder")}
								</Link>
							</div>
						) : null}
					</>
				)}
			/>
			{moreFailed ? (
				<LoadFailure onRetry={onLoadMore} />
			) : hasMore ? (
				<Button
					size="sm"
					variant="bordered"
					color="default"
					isLoading={loadingMore}
					loadingLabel={t("loading")}
					disabled={loadingMore}
					onClick={onLoadMore}
				>
					{t("loadMore")}
				</Button>
			) : null}
		</div>
	);
}

function recordKey(record: EarningsRecord) {
	return record.id;
}

function orderHref(orderNo: string) {
	return `/seller-center/orders/${encodeURIComponent(orderNo)}`;
}

function OrderNumber({
	orderNo,
	canOpen,
}: {
	orderNo: string;
	canOpen: boolean;
}) {
	const t = useTranslations("sellerCenter.earnings.row");
	const text = t("orderNo", { orderNo });
	return canOpen ? <Link href={orderHref(orderNo)}>{text}</Link> : text;
}
