"use client";

import {
	type BuyerOrder,
	OrderLineReviewState,
	OrderSource,
	OrderStatus,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import {
	orderingBuyerOrderCancelAction,
	orderingBuyerOrderConfirmReceiptAction,
	orderingBuyerOrderPayAction,
} from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import * as React from "react";
import { Drawer } from "@/components/shared/Drawer";
import Link from "@/components/shared/Link";
import Button from "@/components/ui/Button";
import CancelOrderDialog from "@/features/account/screens/orders/CancelOrderDialog";
import ConfirmReceiptDialog from "@/features/account/screens/orders/ConfirmReceiptDialog";
import QuoteCancelNotice from "@/features/account/screens/orders/QuoteCancelNotice";
import { buyerOrderStatusBadgeClass } from "@/features/account/screens/orders/statusBadgeStyles";
import { orderAfterSaleBadge } from "@/features/after-sales/presentation";
import OrderLineList from "@/features/orders/components/OrderLineList";
import {
	formatOrderMoney,
	formatOrderTime,
	orderStatusText,
} from "@/features/orders/components/orderPresentation";
import { actionErrorText } from "@/lib/connect/error-text";
import { useBuyerOrder } from "@/lib/hooks/useBuyerOrders";
import { useDefaultErrorText, useUiText } from "@/lib/i18n/ui-text";
import { isFullyRefunded, openAfterSale } from "@/lib/orders/after-sale";
import { storeCardView } from "@/lib/seller/storeCardView";
import { useStoreCardText } from "@/lib/seller/useStoreCardViews";

export default function OrderQuickActionDrawer({
	orderNo,
	onClose,
}: {
	orderNo: string | null;
	onClose: () => void;
}) {
	const t = useTranslations("buyerOrders.drawer");
	const tCommon = useTranslations("common");
	const defaultErrors = useDefaultErrorText();
	const { order, error, retry } = useBuyerOrder(orderNo ?? undefined);
	const [confirming, setConfirming] = React.useState(false);
	const [cancelling, setCancelling] = React.useState(false);

	// biome-ignore lint/correctness/useExhaustiveDependencies: orderNo is the intended trigger.
	React.useEffect(() => {
		setConfirming(false);
		setCancelling(false);
	}, [orderNo]);

	return (
		<>
			<Drawer
				open={orderNo !== null}
				onClose={onClose}
				side="right"
				title={t("title")}
				className="max-w-md"
				footer={
					order ? (
						<div className="flex w-full flex-col gap-2">
							<NextStepAction
								order={order}
								onConfirm={() => setConfirming(true)}
								onCancel={() => setCancelling(true)}
							/>
							<Button
								href={`/account/orders/${order.orderNo}`}
								variant="bordered"
								color="default"
								onClick={onClose}
							>
								{t("viewDetail")}
							</Button>
						</div>
					) : null
				}
			>
				{order ? (
					<DrawerOrder order={order} onNavigate={onClose} />
				) : error ? (
					<div className="flex flex-col items-center gap-3 py-6">
						<p className="m-0 text-sm text-danger-700" role="alert">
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
				) : (
					<p className="py-6 text-center text-sm text-foreground-soft">
						{t("loading")}
					</p>
				)}
			</Drawer>
			<ConfirmReceiptDialog
				orderNo={orderNo ?? ""}
				open={confirming}
				onClose={() => setConfirming(false)}
			/>
			{order ? (
				<CancelOrderDialog
					key={order.orderNo}
					order={order}
					open={cancelling}
					onClose={() => setCancelling(false)}
				/>
			) : null}
		</>
	);
}

function DrawerOrder({
	order,
	onNavigate,
}: {
	order: BuyerOrder;
	onNavigate: () => void;
}) {
	const t = useTranslations("buyerOrders.drawer");
	const ut = useUiText();
	const storeText = useStoreCardText();
	const store = storeCardView(order.store, storeText);
	const badge = orderAfterSaleBadge(ut, {
		role: "buyer",
		entry: openAfterSale(order.afterSales),
		refunds: order.refunds,
		payable: order.amounts?.payableAmount,
		now: Date.now(),
	});

	return (
		<div className="flex flex-col gap-4">
			<div className="flex items-center justify-between gap-3">
				{store?.href ? (
					<Link
						href={store.href}
						onClick={onNavigate}
						className="text-base font-semibold text-inherit no-underline hover:text-hk-primary"
					>
						{store.name}
					</Link>
				) : (
					<strong className="text-base font-semibold">
						{store?.name}
						{store?.labelText ? (
							<small className="ml-2 font-normal text-foreground-muted">
								{store.labelText}
							</small>
						) : null}
					</strong>
				)}
				<span className="flex shrink-0 flex-wrap justify-end gap-1.5">
					<span
						className={`rounded-full px-2.5 py-1 text-xs font-semibold ${buyerOrderStatusBadgeClass(order.status)}`}
					>
						{orderStatusText(ut, order.status)}
					</span>
					{badge ? (
						<span
							className={`rounded-full px-2.5 py-1 text-xs font-semibold ${buyerOrderStatusBadgeClass(badge.tone)}`}
						>
							{badge.text}
						</span>
					) : null}
				</span>
			</div>

			<OrderLineList lines={order.lines} source={order.source} />

			<dl className="m-0 flex flex-col gap-1 border-t border-divider pt-3 text-xs text-foreground-soft">
				<div className="flex justify-between">
					<dt>{t("payable")}</dt>
					<dd className="m-0 font-bold text-hk-primary">
						{formatOrderMoney(order.amounts?.payableAmount)}
					</dd>
				</div>
				<div className="flex justify-between">
					<dt>{t("orderNo")}</dt>
					<dd className="m-0 font-medium text-hk-body">{order.orderNo}</dd>
				</div>
				<div className="flex justify-between">
					<dt>{t("placedAt")}</dt>
					<dd className="m-0 text-hk-body">
						{formatOrderTime(order.timeline?.placedAt)}
					</dd>
				</div>
			</dl>
		</div>
	);
}

function NextStepAction({
	order,
	onConfirm,
	onCancel,
}: {
	order: BuyerOrder;
	onConfirm: () => void;
	onCancel: () => void;
}) {
	const t = useTranslations("buyerOrders.actions");
	const ut = useUiText();

	if (order.status === OrderStatus.PENDING_PAYMENT) {
		return (
			<>
				<Button href={`/orders/${encodeURIComponent(order.orderNo)}`}>
					{ut(orderingBuyerOrderPayAction())}
				</Button>
				<Button variant="bordered" color="default" onClick={onCancel}>
					{ut(orderingBuyerOrderCancelAction())}
				</Button>
			</>
		);
	}

	if (order.status === OrderStatus.PAID) {
		if (order.source !== OrderSource.QUOTE) {
			return (
				<Button variant="bordered" color="default" onClick={onCancel}>
					{ut(orderingBuyerOrderCancelAction())}
				</Button>
			);
		}
		return <QuoteCancelNotice order={order} />;
	}

	if (
		order.status === OrderStatus.SHIPPED &&
		!order.timeline?.receiptConfirmedAt &&
		!isFullyRefunded(order.amounts?.payableAmount, order.refunds)
	) {
		return (
			<Button onClick={onConfirm}>
				{ut(orderingBuyerOrderConfirmReceiptAction())}
			</Button>
		);
	}

	if (
		order.lines.some(
			(line) => line.reviewState === OrderLineReviewState.REVIEWABLE,
		)
	) {
		return (
			<Button href={`/account/orders/${order.orderNo}/review`}>
				{t("review")}
			</Button>
		);
	}

	return null;
}
