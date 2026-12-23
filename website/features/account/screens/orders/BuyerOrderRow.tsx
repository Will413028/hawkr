"use client";

import { timestampMs } from "@bufbuild/protobuf/wkt";
import {
	type BuyerOrderListItem,
	OrderStatus,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { commonUnit, commonUnknown } from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import AppImage from "@/components/shared/AppImage";
import Avatar from "@/components/shared/Avatar";
import OrderPaymentCountdown from "@/features/account/screens/orders/OrderPaymentCountdown";
import { buyerOrderStatusBadgeClass } from "@/features/account/screens/orders/statusBadgeStyles";
import { orderAfterSaleBadge } from "@/features/after-sales/presentation";
import {
	formatOrderMoney,
	orderStatusText,
} from "@/features/orders/components/orderPresentation";
import { formatTaipeiDate } from "@/lib/date/taipei";
import { optionalText, useUiText } from "@/lib/i18n/ui-text";
import { imageUri } from "@/lib/media/image";
import { storeCardView } from "@/lib/seller/storeCardView";
import { useStoreCardText } from "@/lib/seller/useStoreCardViews";

export default function BuyerOrderRow({
	order,
	onOpen,
}: {
	order: BuyerOrderListItem;
	onOpen: (orderNo: string) => void;
}) {
	const t = useTranslations("buyerOrders.list");
	const ut = useUiText();
	const storeText = useStoreCardText();
	const store = storeCardView(order.store, storeText);
	const first = order.lines[0];
	const badge = orderAfterSaleBadge(ut, {
		role: "buyer",
		entry: order.afterSale,
		refunds: order.refunds,
		payable: order.payableAmount,
		now: Date.now(),
	});
	const coverSrc = imageUri(first?.image, "thumb") ?? "";

	return (
		<li className="bg-content1 border border-divider rounded-hkui-lg transition-colors duration-200 hover:border-hkui-primary-200">
			<button
				type="button"
				onClick={() => onOpen(order.orderNo)}
				className="flex w-full flex-col gap-3 p-4 text-left text-inherit no-underline cursor-pointer"
			>
				<div className="flex justify-between items-center gap-3">
					<span className="flex min-w-0 items-center gap-2">
						<span className="grid place-items-center w-7 h-7 shrink-0 overflow-hidden rounded-full bg-default-100">
							<Avatar
								src={store?.logoUrl}
								name={store?.name ?? ""}
								alt=""
								entity="seller"
								fallback="empty"
								loading="eager"
								className="w-full h-full object-cover"
							/>
						</span>
						<strong className="truncate text-base font-semibold">
							{store?.name}
						</strong>
					</span>
					<span className="flex shrink-0 flex-wrap justify-end gap-1.5">
						<span
							className={`text-xs font-semibold px-2.5 py-1 rounded-full ${buyerOrderStatusBadgeClass(order.status)}`}
						>
							{orderStatusText(ut, order.status)}
						</span>
						{badge ? (
							<span
								className={`text-xs font-semibold px-2.5 py-1 rounded-full ${buyerOrderStatusBadgeClass(badge.tone)}`}
							>
								{badge.text}
							</span>
						) : null}
					</span>
				</div>
				<div className="flex gap-3 items-center">
					{coverSrc ? (
						<AppImage
							src={coverSrc}
							alt={first?.productTitle ?? ""}
							width={64}
							height={64}
							className="w-16 h-16 shrink-0 rounded-hkui-md object-cover bg-default-100"
							loading="eager"
							sizes="64px"
						/>
					) : null}
					<div className="flex min-w-0 flex-col gap-[2px] text-sm text-hk-body">
						{order.lines.slice(0, 2).map((line) => (
							<span key={line.id}>
								{line.productTitle} {line.skuName}
								<small className="text-foreground-soft">
									{" "}
									{line.productId || line.unit === undefined
										? `× ${line.quantity}`
										: `${line.quantity} ${optionalText(ut, commonUnit(line.unit)) ?? ut(commonUnknown())}`}
								</small>
							</span>
						))}
						{order.lines.length > 2 ? (
							<small className="text-foreground-soft">
								{t("moreLines", { count: order.lines.length })}
							</small>
						) : null}
					</div>
				</div>
				<div className="flex justify-between items-end gap-3">
					<span className="text-xs text-foreground-soft">
						{order.placedAt
							? formatTaipeiDate(timestampMs(order.placedAt))
							: ""}{" "}
						· {order.orderNo}
					</span>
					<strong className="text-base text-hk-primary font-bold">
						{t("payable", { amount: formatOrderMoney(order.payableAmount) })}
					</strong>
				</div>
				{order.status === OrderStatus.PENDING_PAYMENT && order.paymentDueAt ? (
					<OrderPaymentCountdown
						deadline={timestampMs(order.paymentDueAt)}
						className="inline-flex items-center gap-1 text-xs font-semibold data-[expired=true]:text-foreground-soft data-[expired=true]:font-medium"
					/>
				) : null}
			</button>
		</li>
	);
}
