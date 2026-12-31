"use client";

import { errorText } from "@hawkr/api/connect/errors";
import {
	OrderStatus,
	type SellerOrder,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import {
	orderingSellerOrderCancelAction,
	orderingSellerOrderOpenShipFormAction,
	orderingSellerOrderShipByBanner,
	orderingSellerOrderShippingTitle,
} from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import { BackLink } from "@/components/shared/BackLink";
import { useDrawerMutated } from "@/components/shared/Drawer";
import Button, { buttonClasses } from "@/components/ui/Button";
import { DrawerSkeleton } from "@/components/ui/DrawerSkeleton";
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
import {
	useRecipientReveal,
	useRefundCapability,
	useSellerOrder,
	useShipCapability,
} from "@/lib/hooks/useSellerOrders";
import { useDefaultErrorText, useUiText } from "@/lib/i18n/ui-text";
import { openAfterSale } from "@/lib/orders/after-sale";
import { useSellerDataScope } from "@/lib/seller-data/scope";
import { useChatDrawerStore } from "@/lib/state/chat-drawer-store";
import AfterSaleSellerSection from "./AfterSaleSellerSection";
import CancelSellerOrderDialog from "./CancelSellerOrderDialog";
import OrderEarningsCard from "./OrderEarningsCard";
import SellerRefundAction from "./SellerRefundAction";
import ShipOrderDialog from "./ShipOrderDialog";
import { sellerOrderStatusClass } from "./sellerOrderPresentation";

export default function OrderDetailClient({
	orderNo,
	bare = false,
}: {
	orderNo: string;

	bare?: boolean;
}) {
	const t = useTranslations("sellerOrders");
	const ut = useUiText();
	const defaults = useDefaultErrorText();
	const { order, loading, notFound, error, retry } = useSellerOrder(orderNo);
	const { notify } = useDrawerMutated();
	const scope = useSellerDataScope();
	const canViewRecipient = scope.hasCapability("orders.view_recipient");
	const reveal = useRecipientReveal(orderNo);
	const [shipping, setShipping] = React.useState(false);
	const [cancelling, setCancelling] = React.useState(false);

	const back = bare ? null : (
		<BackLink
			fallbackHref={`${scope.workspaceBase}/orders`}
			className="seller-order-detail__back"
		>
			<AppIcon name="arrow-left" size={16} />
			{t("detail.back")}
		</BackLink>
	);

	if (loading && !order) {
		return (
			<div className="seller-order-detail">
				<DrawerSkeleton rows={3} className="p-4" />
			</div>
		);
	}

	if (!order) {
		return (
			<div className="seller-order-detail">
				<p className="seller-order-detail__error" role="alert">
					{notFound || !error
						? t("detail.notFound")
						: errorText(error, defaults)}
				</p>
				{notFound ? null : (
					<Button
						size="sm"
						variant="bordered"
						color="default"
						onClick={() => void retry()}
					>
						{t("retry")}
					</Button>
				)}
				{back}
			</div>
		);
	}

	const recipientRemoved = order.personalDataClearedAt !== undefined;
	const contact = recipientRemoved ? null : reveal.contact;
	const recipient = contact?.recipient ?? order.recipient;
	const buyerNote = contact?.buyerNote ?? order.buyerNote;
	const contactable =
		!recipientRemoved && (canViewRecipient || Boolean(contact?.recipient));
	const badge = orderAfterSaleBadge(ut, {
		role: "seller",
		entry: openAfterSale(order.afterSales),
		refunds: order.refunds,
		payable: order.amounts?.payableAmount,
		now: Date.now(),
	});

	return (
		<div
			className={`seller-order-detail-page${
				bare ? " seller-order-detail-page--bare" : ""
			}`}
			style={bare ? { position: "relative" } : undefined}
		>
			<div
				className="seller-order-detail"
				style={bare ? { position: "relative", zIndex: 1 } : undefined}
			>
				<header className="seller-order-detail__head">
					{back}
					<div className="seller-order-detail__title">
						<h1>{t("detail.title", { orderNo: order.orderNo })}</h1>
						<span
							className={`seller-orders__status ${sellerOrderStatusClass(order.status)}`}
						>
							{orderStatusText(ut, order.status)}
						</span>
						{badge ? (
							<span
								className={`seller-orders__status ${sellerOrderStatusClass(badge.tone)}`}
							>
								{badge.text}
							</span>
						) : null}
						<CopyButton
							value={order.orderNo}
							label={t("detail.copyOrderNo")}
							copiedLabel={t("detail.copied")}
						/>
					</div>
					<small>
						{t("detail.placedAt", {
							time: formatOrderTime(order.timeline?.placedAt),
						})}
					</small>
				</header>

				<OrderTimeline
					status={order.status}
					timeline={order.timeline}
					cancellation={order.cancellation}
					refunds={order.refunds}
				/>

				<div className="seller-order-detail__grid">
					<section className="seller-card seller-order-detail__main">
						<header className="seller-card__head">
							<h2>{t("detail.items", { count: order.lines.length })}</h2>
						</header>
						<OrderLineList
							lines={order.lines}
							source={order.source}
							linkProducts={scope.hasCapability("products.public_link")}
						/>
					</section>

					<aside className="seller-order-detail__side">
						<AfterSaleSellerSection order={order} onMutated={notify} />
						<SellerRefundAction order={order} onMutated={notify} />
						{order.status === OrderStatus.CANCELLED ? null : (
							<RefundList
								refunds={order.refunds}
								sellerRefunds={order.sellerRefunds}
							/>
						)}
						<ShipSection
							order={order}
							onShip={() => setShipping(true)}
							onCancel={() => setCancelling(true)}
						/>
						<OrderShippingInfo
							recipient={recipient}
							recipientRemoved={recipientRemoved}
							shippingOptionName={order.shippingOptionName}
							shipments={order.shipments}
							copyableContact={contactable}
							contactAction={
								recipientRemoved || canViewRecipient || contact ? null : (
									<div className="mt-3 flex flex-col items-start gap-2">
										<Button
											size="sm"
											variant="bordered"
											color="default"
											onClick={() => void reveal.reveal()}
											isLoading={reveal.pending}
											loadingLabel={t("reveal.pending")}
										>
											{t("reveal.action")}
										</Button>
										{reveal.error ? (
											<p className="m-0 text-sm text-danger-700" role="alert">
												{errorText(reveal.error, defaults)}
											</p>
										) : null}
									</div>
								)
							}
						/>
						<BuyerSection
							order={order}
							phone={contactable ? recipient?.phone : undefined}
						/>
						{buyerNote ? (
							<section className="seller-card">
								<header className="seller-card__head">
									<h2>{t("detail.note")}</h2>
								</header>
								<p className="m-0 whitespace-pre-wrap break-words text-sm">
									{buyerNote}
								</p>
							</section>
						) : null}
						<OrderAmountSummary
							amounts={order.amounts}
							paidAt={order.timeline?.paidAt}
						/>
						{order.status === OrderStatus.CANCELLED ? null : (
							<OrderEarningsCard
								orderNo={order.orderNo}
								status={order.status}
							/>
						)}
					</aside>
				</div>

				{shipping ? (
					<ShipOrderDialog
						orderNo={order.orderNo}
						onClose={() => setShipping(false)}
						onShipped={notify}
					/>
				) : null}
				{cancelling ? (
					<CancelSellerOrderDialog
						order={order}
						onClose={() => setCancelling(false)}
						onCancelled={notify}
					/>
				) : null}
			</div>
		</div>
	);
}

function ShipSection({
	order,
	onShip,
	onCancel,
}: {
	order: SellerOrder;
	onShip: () => void;
	onCancel: () => void;
}) {
	const t = useTranslations("sellerOrders.shipping");
	const ut = useUiText();
	const { canShip, suspended } = useShipCapability();
	const { canRefund } = useRefundCapability();
	const dueAt = order.timeline?.handlingDueAt;
	const completionDueAt = order.timeline?.completionDueAt;

	if (order.status === OrderStatus.PAID) {
		return (
			<section className="seller-card">
				<header className="seller-card__head">
					<h2>{ut(orderingSellerOrderShippingTitle())}</h2>
				</header>
				{dueAt ? (
					<p className="m-0 text-sm">
						{ut(
							orderingSellerOrderShipByBanner({
								time: formatOrderTime(dueAt),
							}),
						)}
					</p>
				) : null}
				{canShip || canRefund ? (
					<div className="mt-3 flex flex-wrap gap-2">
						{canShip ? (
							<Button size="sm" disabled={suspended} onClick={onShip}>
								{ut(orderingSellerOrderOpenShipFormAction())}
							</Button>
						) : null}
						{canRefund ? (
							<Button
								size="sm"
								variant="bordered"
								color="default"
								disabled={suspended}
								onClick={onCancel}
							>
								{ut(orderingSellerOrderCancelAction())}
							</Button>
						) : null}
					</div>
				) : null}
			</section>
		);
	}
	if (order.shipments.length > 0 && completionDueAt) {
		if (order.timeline?.completedAt) return null;
		return (
			<p className="m-0 text-sm text-hk-muted">
				{t("expectedCompletion", { time: formatOrderTime(completionDueAt) })}
			</p>
		);
	}
	return null;
}

function BuyerSection({
	order,
	phone,
}: {
	order: SellerOrder;
	phone?: string;
}) {
	const t = useTranslations("sellerOrders");
	const openChat = useChatDrawerStore((state) => state.openChat);
	const buyer = order.buyer;
	const name = buyer?.deleted
		? t("deletedBuyer")
		: buyer?.displayName.trim() || "—";
	const canMessage = useSellerDataScope().hasCapability("orders.message_buyer");
	const chatId =
		canMessage && order.timeline?.paidAt && buyer && !buyer.deleted
			? buyer.buyerId
			: "";
	return (
		<section className="seller-card">
			<header className="seller-card__head">
				<h2>{t("detail.buyer")}</h2>
			</header>
			<p className="m-0 text-sm">{name}</p>
			{phone || chatId ? (
				<div className="seller-order-detail__quick-actions">
					{phone ? (
						<a
							className={buttonClasses({
								variant: "bordered",
								color: "default",
								size: "sm",
							})}
							href={`tel:${phone}`}
						>
							<AppIcon name="call" size={18} />
							{t("detail.call")}
						</a>
					) : null}
					{chatId ? (
						<button
							type="button"
							className={buttonClasses({
								variant: "bordered",
								color: "default",
								size: "sm",
							})}
							onClick={() => openChat(chatId, { name })}
						>
							<AppIcon name="send" size={18} />
							{t("detail.message")}
						</button>
					) : null}
				</div>
			) : null}
		</section>
	);
}

function CopyButton({
	value,
	label,
	copiedLabel,
}: {
	value: string;
	label: string;
	copiedLabel: string;
}) {
	const [copied, setCopied] = React.useState(false);
	const copy = async () => {
		try {
			await navigator.clipboard.writeText(value);
			setCopied(true);
			window.setTimeout(() => setCopied(false), 1500);
		} catch {
			setCopied(false);
		}
	};
	return (
		<button
			type="button"
			className="seller-order-detail__inline-action"
			onClick={() => void copy()}
		>
			{copied ? copiedLabel : label}
		</button>
	);
}
