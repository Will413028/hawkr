"use client";

import { Code, ConnectError } from "@connectrpc/connect";
import {
	type BuyerOrder,
	OrderLineReviewState,
	OrderSource,
	OrderStatus,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import {
	orderingAfterSaleHelpAction,
	orderingAfterSaleOpenBanner,
	orderingBuyerOrderCancelAction,
	orderingBuyerOrderConfirmReceiptAction,
	orderingBuyerOrderPaidBanner,
	orderingBuyerOrderPayAction,
	orderingBuyerOrderPendingPaymentBanner,
	orderingBuyerOrderReceiptConfirmedBanner,
	orderingBuyerOrderShippedBanner,
} from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import * as React from "react";
import Avatar from "@/components/shared/Avatar";
import Link from "@/components/shared/Link";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import Button from "@/components/ui/Button";
import CancelOrderDialog from "@/features/account/screens/orders/CancelOrderDialog";
import ConfirmReceiptDialog from "@/features/account/screens/orders/ConfirmReceiptDialog";
import QuoteCancelNotice from "@/features/account/screens/orders/QuoteCancelNotice";
import { buyerOrderStatusBadgeClass } from "@/features/account/screens/orders/statusBadgeStyles";
import AfterSaleSummaryCard from "@/features/after-sales/components/AfterSaleSummaryCard";
import RefundList from "@/features/after-sales/components/RefundList";
import { orderAfterSaleBadge } from "@/features/after-sales/presentation";
import OrderAmountSummary from "@/features/orders/components/OrderAmountSummary";
import OrderLineList from "@/features/orders/components/OrderLineList";
import OrderShippingInfo from "@/features/orders/components/OrderShippingInfo";
import OrderTimeline from "@/features/orders/components/OrderTimeline";
import {
	formatOrderTime,
	orderStatusText,
} from "@/features/orders/components/orderPresentation";
import SellerChatButton from "@/features/seller/components/SellerChatButton";
import { actionErrorText } from "@/lib/connect/error-text";
import { useBuyerOrder } from "@/lib/hooks/useBuyerOrders";
import { useDefaultErrorText, useUiText } from "@/lib/i18n/ui-text";
import {
	isFullyRefunded,
	latestAfterSale,
	openAfterSale,
} from "@/lib/orders/after-sale";
import { storeCardView } from "@/lib/seller/storeCardView";
import { useStoreCardText } from "@/lib/seller/useStoreCardViews";

function OrderStoreRow({ order }: { order: BuyerOrder }) {
	const t = useTranslations("buyerOrders.detail");
	const storeText = useStoreCardText();
	const store = storeCardView(order.store, storeText);
	if (!store) return null;

	const identity = (
		<>
			<span className="grid place-items-center w-9 h-9 shrink-0 overflow-hidden rounded-full bg-default-100">
				<Avatar
					src={store.logoUrl}
					name={store.name}
					alt=""
					entity="seller"
					fallback="empty"
					loading="eager"
					className="w-full h-full object-cover"
				/>
			</span>
			<strong className="min-w-0 truncate text-base font-semibold">
				{store.name}
				{store.labelText ? (
					<small className="ml-2 font-normal text-foreground-muted">
						{store.labelText}
					</small>
				) : null}
			</strong>
		</>
	);

	return (
		<div className="flex flex-wrap items-center gap-3 mb-3 pb-3 border-b border-divider">
			<div className="flex min-w-0 flex-1 items-center gap-3">{identity}</div>
			{store.href ? (
				<Link
					href={store.href}
					className="text-sm text-foreground-muted no-underline hover:underline"
				>
					{t("enterStore")}
				</Link>
			) : null}
			<SellerChatButton sellerId={store.id} />
		</div>
	);
}

function BackToList() {
	const t = useTranslations("buyerOrders.detail");
	return (
		<Button href="/account/orders" variant="bordered" color="default" size="sm">
			{t("back")}
		</Button>
	);
}

export default function OrderDetailClient({ orderNo }: { orderNo: string }) {
	const t = useTranslations("buyerOrders.detail");
	const tCommon = useTranslations("common");
	const tActions = useTranslations("buyerOrders.actions");
	const ut = useUiText();
	const defaultErrors = useDefaultErrorText();
	const { order, loading, error, retry } = useBuyerOrder(orderNo);
	const [confirming, setConfirming] = React.useState(false);
	const [cancelling, setCancelling] = React.useState(false);

	if (loading && !order) {
		return (
			<div>
				<h1 className="sr-only">{t("title")}</h1>
				<p>{t("loading")}</p>
			</div>
		);
	}

	if (!order) {
		const notFound =
			error instanceof ConnectError && error.code === Code.NotFound;
		return (
			<div>
				<SellerPageShell
					title={notFound ? t("notFound") : t("title")}
					actions={<BackToList />}
				>
					{error && !notFound ? (
						<div className="flex flex-wrap items-center gap-3">
							<p
								className="m-0 text-sm font-semibold text-danger-700"
								role="alert"
							>
								{actionErrorText(error, defaultErrors)}
							</p>
							<Button
								size="sm"
								variant="bordered"
								color="default"
								onClick={() => void retry()}
							>
								{tCommon("retry")}
							</Button>
						</div>
					) : null}
				</SellerPageShell>
			</div>
		);
	}

	const latest = latestAfterSale(order.afterSales);
	const badge = orderAfterSaleBadge(ut, {
		role: "buyer",
		entry: openAfterSale(order.afterSales),
		refunds: order.refunds,
		payable: order.amounts?.payableAmount,
		now: Date.now(),
	});
	const reviewable = order.lines.some(
		(line) => line.reviewState === OrderLineReviewState.REVIEWABLE,
	);

	return (
		<div>
			<SellerPageShell
				title={t("title")}
				subtitle={
					<>
						{order.orderNo} ·{" "}
						<span
							className={`text-xs font-semibold px-2.5 py-1 rounded-full ${buyerOrderStatusBadgeClass(order.status)}`}
						>
							{orderStatusText(ut, order.status)}
						</span>
						{badge ? (
							<span
								className={`ml-1.5 text-xs font-semibold px-2.5 py-1 rounded-full ${buyerOrderStatusBadgeClass(badge.tone)}`}
							>
								{badge.text}
							</span>
						) : null}
						{order.timeline?.placedAt
							? `　${t("createdAt", { time: formatOrderTime(order.timeline.placedAt) })}`
							: ""}
					</>
				}
				actions={<BackToList />}
			>
				<div className="flex flex-col gap-[18px] min-w-0">
					<OrderTimeline
						status={order.status}
						timeline={order.timeline}
						cancellation={order.cancellation}
						refunds={order.refunds}
					/>

					{latest ? <AfterSaleSummaryCard entry={latest} /> : null}

					<StatusBanner
						order={order}
						onConfirm={() => setConfirming(true)}
						onCancel={() => setCancelling(true)}
					/>

					{order.status === OrderStatus.CANCELLED ? null : (
						<RefundList
							refunds={order.refunds}
							sellerRefunds={order.sellerRefunds}
						/>
					)}

					<div className="grid gap-[18px] lg:grid-cols-[minmax(0,1fr)_320px] lg:items-start">
						<div className="lg:col-start-2 lg:row-start-1">
							<OrderShippingInfo
								recipient={order.recipient}
								recipientRemoved={order.personalDataClearedAt !== undefined}
								shippingOptionName={order.shippingOptionName}
								shipments={order.shipments}
							/>
						</div>
						<section className="bg-content1 border border-divider rounded-hkui-lg p-5 lg:col-start-1 lg:row-start-1 lg:row-span-2">
							<OrderStoreRow order={order} />
							<h2 className="text-base font-semibold mb-3">
								{t("items", { count: order.lines.length })}
							</h2>
							<OrderLineList lines={order.lines} source={order.source} />
							{order.buyerNote ? (
								<p className="m-0 mt-3 pt-3 border-t border-divider text-sm break-words">
									{t("note", { note: order.buyerNote })}
								</p>
							) : null}
						</section>
						<div className="lg:col-start-2 lg:row-start-2">
							<OrderAmountSummary
								amounts={order.amounts}
								paidAt={order.timeline?.paidAt}
							/>
						</div>
					</div>

					{reviewable ? (
						<section className="flex justify-end">
							<Button href={`/account/orders/${order.orderNo}/review`}>
								{tActions("review")}
							</Button>
						</section>
					) : null}
				</div>
			</SellerPageShell>
			<ConfirmReceiptDialog
				orderNo={order.orderNo}
				open={confirming}
				onClose={() => setConfirming(false)}
			/>
			<CancelOrderDialog
				order={order}
				open={cancelling}
				onClose={() => setCancelling(false)}
			/>
		</div>
	);
}

function StatusBanner({
	order,
	onConfirm,
	onCancel,
}: {
	order: BuyerOrder;
	onConfirm: () => void;
	onCancel: () => void;
}) {
	const ut = useUiText();
	const times = order.timeline;
	const confirmedAt = times?.receiptConfirmedAt;

	let text: string;
	let action: React.ReactNode = null;
	let notice: React.ReactNode = null;
	const cancelButton = (
		<Button variant="bordered" color="default" onClick={onCancel}>
			{ut(orderingBuyerOrderCancelAction())}
		</Button>
	);
	switch (order.status) {
		case OrderStatus.PENDING_PAYMENT:
			text = ut(
				orderingBuyerOrderPendingPaymentBanner({
					time: formatOrderTime(times?.paymentDueAt),
				}),
			);
			action = (
				<>
					{cancelButton}
					<Button href={`/orders/${encodeURIComponent(order.orderNo)}`}>
						{ut(orderingBuyerOrderPayAction())}
					</Button>
				</>
			);
			break;
		case OrderStatus.PAID:
			text = ut(
				orderingBuyerOrderPaidBanner({
					time: formatOrderTime(times?.handlingDueAt),
				}),
			);
			if (order.source === OrderSource.QUOTE) {
				notice = <QuoteCancelNotice order={order} />;
			} else {
				action = cancelButton;
			}
			break;
		case OrderStatus.SHIPPED: {
			const open = openAfterSale(order.afterSales) !== undefined;
			const refunded = isFullyRefunded(
				order.amounts?.payableAmount,
				order.refunds,
			);
			if (!open && !refunded) {
				action = (
					<Button
						variant="bordered"
						color="default"
						href={`/account/orders/${encodeURIComponent(order.orderNo)}/return`}
					>
						{ut(orderingAfterSaleHelpAction())}
					</Button>
				);
			}
			if (confirmedAt) {
				text = ut(
					orderingBuyerOrderReceiptConfirmedBanner({
						time: formatOrderTime(confirmedAt),
						completion: formatOrderTime(times?.completionDueAt),
					}),
				);
			} else {
				text = ut(
					orderingBuyerOrderShippedBanner({
						time: formatOrderTime(times?.completionDueAt),
					}),
				);
				if (!refunded) {
					action = (
						<>
							{action}
							<Button onClick={onConfirm}>
								{ut(orderingBuyerOrderConfirmReceiptAction())}
							</Button>
						</>
					);
				}
			}
			if (open) text = ut(orderingAfterSaleOpenBanner());
			break;
		}
		default:
			return null;
	}

	return (
		<section
			className="flex flex-col gap-3 rounded-hkui-lg border border-divider bg-content1 p-4 sm:flex-row sm:items-center sm:justify-between"
			role="status"
		>
			<div className="flex min-w-0 flex-col gap-2">
				<p className="m-0 text-sm text-hk-body">{text}</p>
				{notice}
			</div>
			{action ? (
				<div className="flex flex-wrap gap-2 max-sm:justify-end">{action}</div>
			) : null}
		</section>
	);
}
