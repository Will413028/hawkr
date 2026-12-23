"use client";

import {
	type BuyerOrder,
	OrderSource,
	OrderStatus,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import {
	orderingBuyerOrderCancelAction,
	orderingBuyerOrderCancelAfterShipment,
	orderingBuyerOrderCancelAlreadyCancelled,
	orderingBuyerOrderCancelPaidBody,
	orderingBuyerOrderCancelPendingNote,
} from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import Button from "@/components/ui/Button";
import { Dialog } from "@/components/ui/Dialog";
import QuoteCancelNotice from "@/features/account/screens/orders/QuoteCancelNotice";
import CancelSubmitError from "@/features/orders/components/CancelSubmitError";
import { formatOrderMoney } from "@/features/orders/components/orderPresentation";
import {
	useCancelOrder,
	useRefreshBuyerOrders,
} from "@/lib/hooks/useBuyerOrders";
import { useUiText } from "@/lib/i18n/ui-text";
import { minorNumber } from "@/lib/money/minor-units";

export default function CancelOrderDialog({
	order,
	open,
	onClose,
}: {
	order: BuyerOrder;
	open: boolean;
	onClose: () => void;
}) {
	const t = useTranslations("orderCancel");
	const ut = useUiText();
	const cancel = useCancelOrder();
	const refresh = useRefreshBuyerOrders();
	const busy = cancel.isPending || cancel.isSuccess;
	const close = () => {
		if (cancel.isPending) return;
		cancel.reset();
		onClose();
	};

	const paidQuote =
		order.status === OrderStatus.PAID && order.source === OrderSource.QUOTE;
	const cancellable =
		order.status === OrderStatus.PENDING_PAYMENT ||
		(order.status === OrderStatus.PAID && !paidQuote);
	const payable = order.amounts?.payableAmount;

	let body: React.ReactNode;
	if (paidQuote) {
		body = <QuoteCancelNotice order={order} onChatOpen={close} />;
	} else if (!busy && order.status === OrderStatus.CANCELLED) {
		body = (
			<p className="m-0">{ut(orderingBuyerOrderCancelAlreadyCancelled())}</p>
		);
	} else if (!busy && !cancellable) {
		body = <p className="m-0">{ut(orderingBuyerOrderCancelAfterShipment())}</p>;
	} else if (order.status === OrderStatus.PAID && minorNumber(payable) > 0) {
		body = (
			<p className="m-0">
				{ut(
					orderingBuyerOrderCancelPaidBody({
						amount: formatOrderMoney(payable),
					}),
				)}
			</p>
		);
	} else {
		body = (
			<>
				<p className="m-0">{t("irreversible")}</p>
				{order.status === OrderStatus.PENDING_PAYMENT ? (
					<p className="m-0 mt-2">
						{ut(orderingBuyerOrderCancelPendingNote())}
					</p>
				) : null}
			</>
		);
	}

	return (
		<Dialog
			open={open}
			onClose={close}
			isDismissable={!cancel.isPending}
			title={t("title")}
			footer={
				!paidQuote && (busy || cancellable) ? (
					<>
						<Button
							variant="bordered"
							color="default"
							disabled={busy}
							onClick={close}
						>
							{t("keep")}
						</Button>
						<Button
							color="danger"
							disabled={busy}
							isLoading={cancel.isPending}
							loadingLabel={t("pending")}
							onClick={() =>
								cancel.mutate(order.orderNo, {
									onSuccess: () => {
										cancel.reset();
										onClose();
									},
								})
							}
						>
							{ut(orderingBuyerOrderCancelAction())}
						</Button>
					</>
				) : (
					<Button variant="bordered" color="default" onClick={close}>
						{t("close")}
					</Button>
				)
			}
		>
			<div className="text-sm leading-relaxed">{body}</div>
			{cancellable ? (
				<CancelSubmitError
					error={cancel.error}
					onRefresh={() => {
						cancel.reset();
						void refresh();
					}}
				/>
			) : null}
		</Dialog>
	);
}
