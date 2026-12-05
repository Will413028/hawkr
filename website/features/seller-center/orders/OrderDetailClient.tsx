"use client";

import * as React from "react";
import AppIcon, { type AppIconName } from "@/components/shared/AppIcon";
import AppImage from "@/components/shared/AppImage";
import { BackLink } from "@/components/shared/BackLink";
import { useDrawerMutated } from "@/components/shared/Drawer";
import PaymentGlyph from "@/components/shared/PaymentGlyph";
import Button, { buttonClasses } from "@/components/ui/Button";
import { DrawerSkeleton } from "@/components/ui/DrawerSkeleton";
import OrderStatusTimeline from "@/features/orders/components/OrderStatusTimeline";
import { SellerOrderInvoiceCard } from "@/features/seller-center/invoices";
import CancelOrderDialog, {
	canCancelOrder,
} from "@/features/seller-center/orders/CancelOrderDialog";
import { SellerOrderAfterSaleCard } from "@/features/seller-center/orders/SellerOrderAfterSaleCard";
import { afterSaleNeedsSeller } from "@/lib/after-sales/status";
import { PAYMENT_METHOD_LABEL } from "@/lib/codemeta/enums";
import { formatTaipeiDateTime } from "@/lib/date/taipei";
import { useOrder } from "@/lib/hooks/useOrders";
import { useSellerAfterSales } from "@/lib/hooks/useSellerAfterSales";
import { resolveCdnUrl } from "@/lib/media/cdn";
import { type OrderReview, STATUS_LABEL } from "@/lib/orders/types";
import { useChatDrawerStore } from "@/lib/state/chat-drawer-store";
import { formatDeadline } from "./orderDisplay";

const orderActionIcons = {
	phoneContact: "call",
	sendMessage: "send",
	cancelOrder: "close",
} as const;

type OrderActionIconName = keyof typeof orderActionIcons;

function OrderActionIcon({ name }: { name: OrderActionIconName }) {
	return (
		<AppIcon
			name={orderActionIcons[name] as AppIconName}
			size={18}
			className="shrink-0"
		/>
	);
}

function OrderActionLabel({
	icon,
	children,
}: {
	icon: OrderActionIconName;
	children: React.ReactNode;
}) {
	return (
		<span className="inline-flex items-center justify-center gap-2">
			<OrderActionIcon name={icon} />
			<span>{children}</span>
		</span>
	);
}

export default function OrderDetailClient({
	orderNo,
	bare = false,
}: {
	orderNo: string;
	/** Rendered inside the orders-list drawer — hide the「← 返回」links since
	 * the Sheet already provides a close button and stays on the list. */
	bare?: boolean;
}) {
	const { order, loading, error, refresh } = useOrder(orderNo, {
		view: "seller",
	});
	const { notify: notifyDrawer } = useDrawerMutated();
	const openChat = useChatDrawerStore((state) => state.openChat);
	const { lookup: afterSaleLookup } = useSellerAfterSales();
	const aftersaleCase = afterSaleLookup.get(orderNo);
	const aftersaleNeedsAction = afterSaleNeedsSeller(aftersaleCase);
	const [cancelOpen, setCancelOpen] = React.useState(false);
	const refreshAfterMutation = React.useCallback(async () => {
		await refresh();
		notifyDrawer();
	}, [notifyDrawer, refresh]);

	if (loading && !order) {
		return (
			<div className="seller-order-detail">
				<DrawerSkeleton rows={3} className="p-4" />
			</div>
		);
	}

	if (error || !order) {
		return (
			<div className="seller-order-detail">
				<p className="seller-order-detail__error" role="alert">
					{error || "找不到訂單"}
				</p>
				{!bare && (
					<BackLink
						fallbackHref="/seller-center/orders"
						className="seller-order-detail__back"
					>
						<AppIcon name="arrow-left" size={16} />
						返回
					</BackLink>
				)}
			</div>
		);
	}

	const created = order.createdAt
		? new Date(
				order.createdAt < 1e12 ? order.createdAt * 1000 : order.createdAt,
			)
		: null;

	const itemCount = (order.items ?? []).reduce(
		(sum, it) => sum + Number(it.quantity || 0),
		0,
	);

	const isShipDeadline =
		order.status === "paid" || order.status === "preparing";
	const deadlineLabel = formatDeadline(order.autoCancelAt);

	const paidStamp = order.paidAt ?? order.payment?.paidAt ?? null;
	const timelineEvents: Partial<Record<string, number>> = {};
	if (order.createdAt) timelineEvents.pending_payment = order.createdAt;
	if (paidStamp) timelineEvents.paid = paidStamp;
	if (order.shipping?.deliveredAt) {
		timelineEvents.completed = order.shipping.deliveredAt;
	}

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
					{!bare && (
						<BackLink
							fallbackHref="/seller-center/orders"
							className="seller-order-detail__back"
						>
							<AppIcon name="arrow-left" size={16} />
							返回
						</BackLink>
					)}
					<div className="seller-order-detail__title">
						<h1>訂單 #{order.orderNo}</h1>
						<span className={`seller-order-detail__status is-${order.status}`}>
							{STATUS_LABEL[order.status] || order.status}
						</span>
						<CopyButton value={order.orderNo} label="複製單號" />
					</div>
					{created && <small>下單時間：{formatTaipeiDateTime(created)}</small>}
					{deadlineLabel && (
						<small
							className={[
								"seller-orders__deadline",
								isShipDeadline
									? "seller-orders__deadline--ship"
									: "seller-orders__deadline--cancel",
							].join(" ")}
						>
							{isShipDeadline ? "出貨期限" : "取消期限"}：{deadlineLabel}
						</small>
					)}
				</header>

				<OrderStatusTimeline
					status={order.status}
					events={timelineEvents}
					cancelReason={order.cancelReason}
					cancelByRole={order.cancelByRole}
					cancelRemark={order.cancelRemark}
					aftersale={aftersaleCase}
				/>

				<div className="seller-order-detail__grid">
					<section className="seller-card seller-order-detail__main">
						<header className="seller-card__head">
							<h2>商品（{itemCount} 件）</h2>
						</header>
						<ul className="seller-order-detail__items">
							{(order.items ?? []).map((it) => {
								const imageSrc = it.image ? resolveCdnUrl(it.image) : "";
								return (
									<li key={String(it.orderItemId)}>
										{imageSrc ? (
											<AppImage
												src={imageSrc}
												alt={it.name}
												width={64}
												height={64}
												sizes="64px"
												preset="thumb"
											/>
										) : (
											<span
												className="seller-order-detail__item-fallback"
												aria-hidden
											/>
										)}
										<div>
											<strong>{it.name}</strong>
											{it.specName && <small>{it.specName}</small>}
										</div>
										<div className="seller-order-detail__item-amt">
											<span>NT$ {Number(it.price || 0).toLocaleString()}</span>
											<small>× {it.quantity}</small>
										</div>
									</li>
								);
							})}
						</ul>

						<dl className="seller-order-detail__totals">
							<div>
								<dt>商品小計</dt>
								<dd>
									NT${" "}
									{Number(
										order.totalOriginalAmount ?? order.totalActualAmount,
									).toLocaleString()}
								</dd>
							</div>
							{order.shippingFee && (
								<div>
									<dt>運費</dt>
									<dd>NT$ {Number(order.shippingFee).toLocaleString()}</dd>
								</div>
							)}
							{order.discount && Number(order.discount) > 0 && (
								<div>
									<dt>折扣</dt>
									<dd>- NT$ {Number(order.discount).toLocaleString()}</dd>
								</div>
							)}
							<div className="seller-order-detail__totals-final">
								<dt>買家實付</dt>
								<dd>NT$ {Number(order.totalActualAmount).toLocaleString()}</dd>
							</div>
							{(order.platformFee || order.sellerNetAmount) && (
								<>
									{order.platformFee && Number(order.platformFee) > 0 && (
										<div className="seller-order-detail__totals-deduction">
											<dt>平台手續費</dt>
											<dd>
												- NT$ {Number(order.platformFee).toLocaleString()}
											</dd>
										</div>
									)}
									{order.sellerNetAmount && (
										<div className="seller-order-detail__totals-net">
											<dt>你的入帳金額</dt>
											<dd>
												NT$ {Number(order.sellerNetAmount).toLocaleString()}
											</dd>
										</div>
									)}
								</>
							)}
						</dl>
					</section>

					<aside className="seller-order-detail__side">
						{aftersaleCase && aftersaleNeedsAction ? (
							<SellerOrderAfterSaleCard aftersale={aftersaleCase} />
						) : null}
						<section className="seller-card">
							<header className="seller-card__head">
								<h2>顧客資訊</h2>
							</header>
							<dl className="seller-order-detail__info">
								<div>
									<dt>收件人</dt>
									<dd>{order.shipping?.receiverName || "—"}</dd>
								</div>
								<div>
									<dt>電話</dt>
									<dd>
										{order.shipping?.receiverPhone || "—"}
										{order.shipping?.receiverPhone && (
											<span className="seller-order-detail__inline-actions">
												<CopyButton value={order.shipping.receiverPhone} />
											</span>
										)}
									</dd>
								</div>
								{order.shipping?.address && (
									<div>
										<dt>地址</dt>
										<dd>
											{(() => {
												const fullAddress = [
													order.shipping.city,
													order.shipping.district,
													order.shipping.address,
												]
													.filter(Boolean)
													.join("");
												return (
													<>
														{fullAddress}
														<span className="seller-order-detail__inline-actions">
															<CopyButton value={fullAddress} />
														</span>
													</>
												);
											})()}
										</dd>
									</div>
								)}
								{order.shipping?.storeName && (
									<div>
										<dt>取件門市</dt>
										<dd>
											{order.shipping.storeName}
											{order.shipping.storeCode && (
												<small> ({order.shipping.storeCode})</small>
											)}
										</dd>
									</div>
								)}
							</dl>
							{(order.shipping?.receiverPhone ||
								order.buyerId ||
								canCancelOrder(order)) && (
								<div className="seller-order-detail__quick-actions">
									{order.shipping?.receiverPhone && (
										<a
											className={buttonClasses({
												variant: "bordered",
												color: "default",
												size: "sm",
											})}
											href={`tel:${order.shipping.receiverPhone}`}
										>
											<OrderActionLabel icon="phoneContact">
												電話聯絡
											</OrderActionLabel>
										</a>
									)}
									{order.buyerId && (
										<button
											type="button"
											className={buttonClasses({
												variant: "bordered",
												color: "default",
												size: "sm",
											})}
											onClick={() => openChat(order.buyerId as string)}
										>
											<OrderActionLabel icon="sendMessage">
												傳送訊息
											</OrderActionLabel>
										</button>
									)}
									{canCancelOrder(order) && (
										<Button
											variant="bordered"
											color="danger"
											size="sm"
											className="hover:!bg-[#ff5a1f]/10 dark:hover:!bg-[#ff8a5b]/10"
											onClick={() => setCancelOpen(true)}
										>
											<OrderActionLabel icon="cancelOrder">
												取消訂單
											</OrderActionLabel>
										</Button>
									)}
								</div>
							)}
						</section>

						{order.review ? <SellerReviewCard review={order.review} /> : null}

						<section className="seller-card">
							<header className="seller-card__head">
								<h2>付款</h2>
							</header>
							<dl className="seller-order-detail__info">
								<div>
									<dt>狀態</dt>
									<dd>{order.payment?.paidAt ? "已付款" : "未付款"}</dd>
								</div>
								{order.payment?.method && (
									<div>
										<dt>方式</dt>
										<dd className="flex min-h-6 items-center gap-2">
											{PAYMENT_METHOD_LABEL[order.payment.method] ? (
												<>
													<PaymentGlyph value={order.payment.method} label="" />
													<span>
														{PAYMENT_METHOD_LABEL[order.payment.method]}
													</span>
												</>
											) : (
												<PaymentGlyph value={order.payment.method} />
											)}
										</dd>
									</div>
								)}
								{order.payment?.tradeNo && (
									<div>
										<dt>交易序號</dt>
										<dd>
											<code>{order.payment.tradeNo}</code>
										</dd>
									</div>
								)}
							</dl>
						</section>

						<SellerOrderInvoiceCard orderNo={orderNo} />

						{aftersaleCase && !aftersaleNeedsAction ? (
							<SellerOrderAfterSaleCard aftersale={aftersaleCase} />
						) : null}
					</aside>
				</div>

				{cancelOpen && (
					<CancelOrderDialog
						order={order}
						onClose={() => setCancelOpen(false)}
						onDone={async () => {
							setCancelOpen(false);
							await refreshAfterMutation();
						}}
					/>
				)}
			</div>
		</div>
	);
}

function CopyButton({
	value,
	label = "複製",
}: {
	value: string;
	label?: string;
}) {
	const [copied, setCopied] = React.useState(false);
	const copy = async () => {
		try {
			await navigator.clipboard.writeText(value);
			setCopied(true);
			window.setTimeout(() => setCopied(false), 1500);
		} catch {}
	};
	return (
		<button
			type="button"
			className="seller-order-detail__inline-action"
			onClick={() => void copy()}
		>
			{copied ? "已複製" : label}
		</button>
	);
}

function SellerReviewCard({ review }: { review: OrderReview }) {
	const rating = Math.max(0, Math.min(5, Math.round(review.rating)));
	return (
		<section className="seller-card">
			<header className="seller-card__head">
				<h2>商品評價</h2>
			</header>
			<div className="seller-order-detail__info">
				<div
					style={{
						display: "flex",
						alignItems: "center",
						fontSize: "1.25rem",
						lineHeight: 1,
					}}
				>
					{[1, 2, 3, 4, 5].map((n) => (
						<span
							key={n}
							style={{
								color:
									rating >= n
										? "var(--hkui-warning)"
										: "var(--hkui-default-200)",
							}}
						>
							<AppIcon name="star" size={20} fill={rating >= n} />
						</span>
					))}
					<span style={{ marginLeft: 8, fontSize: "0.875rem" }}>
						{rating} / 5
					</span>
				</div>
				{review.content ? (
					<p style={{ marginTop: 8, whiteSpace: "pre-wrap" }}>
						{review.content}
					</p>
				) : null}
				{review.createdAt ? (
					<p style={{ marginTop: 8, fontSize: "0.75rem", opacity: 0.7 }}>
						{formatTaipeiDateTime(review.createdAt)}
					</p>
				) : null}
			</div>
		</section>
	);
}
