"use client";

import { fieldMessage, submitError } from "@hawkr/api/connect/submit";
import {
	OrderStatus,
	type SellerOrder,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { goTrimmedRuneCount } from "@hawkr/api/text/server-text";
import {
	orderingBuyerOrderCancelAlreadyCancelled,
	orderingOrderCancellationStatusChangedNotice,
	orderingSellerOrderCancelAction,
	orderingSellerOrderCancelRefundNote,
} from "@hawkr/ui-text/keys";
import { ORDERING_CANCEL_SELLER_ORDER_REQUEST_REMARK_MAX_RUNES as REMARK_MAX } from "@hawkr/ui-text/limits";
import { useTranslations } from "next-intl";
import * as React from "react";
import { Dialog, Textarea } from "@/components/ui";
import Button from "@/components/ui/Button";
import CancelSubmitError from "@/features/orders/components/CancelSubmitError";
import { formatOrderMoney } from "@/features/orders/components/orderPresentation";
import {
	useCancelSellerOrder,
	useRefreshSellerOrders,
} from "@/lib/hooks/useSellerOrders";
import { useDefaultErrorText, useUiText } from "@/lib/i18n/ui-text";
import { minorNumber } from "@/lib/money/minor-units";
import { useNotificationToast } from "@/lib/notifications/toast-context";
import { useSellerDataScope } from "@/lib/seller-data/scope";

interface Props {
	order: SellerOrder;
	onClose: () => void;
	onCancelled?: () => void;
}

export default function CancelSellerOrderDialog({
	order,
	onClose,
	onCancelled,
}: Props) {
	const t = useTranslations("orderCancel");
	const ut = useUiText();
	const defaults = useDefaultErrorText();
	const toast = useNotificationToast();
	const cancel = useCancelSellerOrder();
	const refresh = useRefreshSellerOrders();
	const delegated = useSellerDataScope().delegationSessionId !== null;
	const refunded = minorNumber(order.amounts?.payableAmount) > 0;
	const attempt = React.useRef({ content: "", requestId: "" });
	const [remark, setRemark] = React.useState("");
	const [remarkError, setRemarkError] = React.useState("");
	const busy = cancel.isPending || cancel.isSuccess;
	const cancellable = order.status === OrderStatus.PAID;
	const close = () => {
		if (!cancel.isPending) onClose();
	};

	const failure = cancel.error ? submitError(cancel.error, defaults) : null;
	const serverRemarkError =
		failure?.kind === "fields"
			? fieldMessage(failure.fields, "remark")
			: undefined;
	const shownRemarkError = remarkError || serverRemarkError;

	const submit = async (event: React.FormEvent) => {
		event.preventDefault();
		if (busy) return;
		const length = goTrimmedRuneCount(remark);
		if (length === 0) {
			setRemarkError(t("reasonRequired"));
			return;
		}
		if (length > REMARK_MAX) {
			setRemarkError(t("reasonTooLong", { max: REMARK_MAX }));
			return;
		}
		setRemarkError("");
		const input = { orderNo: order.orderNo, remark };
		const content = JSON.stringify(input);
		if (attempt.current.content !== content) {
			attempt.current = { content, requestId: crypto.randomUUID() };
		}
		try {
			await cancel.mutateAsync({
				...input,
				requestId: attempt.current.requestId,
			});
		} catch {
			return;
		}
		toast.show({ title: t("cancelled") });
		onCancelled?.();
		onClose();
	};

	return (
		<Dialog
			open
			onClose={close}
			isDismissable={!cancel.isPending}
			title={t("sellerTitle")}
			className="max-sm:max-w-full"
		>
			{busy || cancellable ? (
				<form
					noValidate
					className="flex flex-col gap-3"
					onSubmit={(event) => void submit(event)}
				>
					<Textarea
						label={t("reason")}
						value={remark}
						onChange={(event) => {
							setRemark(event.target.value);
							setRemarkError("");
						}}
						errorMessage={shownRemarkError}
						isInvalid={Boolean(shownRemarkError)}
					/>
					{refunded ? (
						<p className="m-0 text-[0.8125rem] text-hk-muted">
							{ut(orderingSellerOrderCancelRefundNote())}
						</p>
					) : null}
					{delegated && refunded ? (
						<p className="m-0 text-sm">
							{t("delegatedRefundAmount", {
								amount: formatOrderMoney(order.amounts?.payableAmount),
							})}
						</p>
					) : null}
					{delegated ? (
						<p className="m-0 text-sm">{t("delegatedActor")}</p>
					) : null}
					{serverRemarkError ? null : (
						<CancelSubmitError
							error={cancel.error}
							onRefresh={() => {
								cancel.reset();
								void refresh();
							}}
						/>
					)}
					<div className="flex justify-end gap-2">
						<Button
							type="button"
							variant="bordered"
							color="default"
							onClick={close}
							disabled={busy}
						>
							{t("keep")}
						</Button>
						<Button
							type="submit"
							color="danger"
							disabled={busy}
							isLoading={cancel.isPending}
							loadingLabel={t("pending")}
						>
							{ut(orderingSellerOrderCancelAction())}
						</Button>
					</div>
				</form>
			) : (
				<div className="flex flex-col gap-3">
					<p className="m-0 text-sm" role="status">
						{order.status === OrderStatus.CANCELLED
							? ut(orderingBuyerOrderCancelAlreadyCancelled())
							: ut(orderingOrderCancellationStatusChangedNotice())}
					</p>
					<div className="flex justify-end">
						<Button variant="bordered" color="default" onClick={onClose}>
							{t("close")}
						</Button>
					</div>
				</div>
			)}
		</Dialog>
	);
}
