"use client";

import {
	type AfterSale,
	type AfterSaleEvidence,
	AfterSaleEvidenceRole,
	Carrier,
	NotReceivedReportStatus,
	ReturnRequestStatus,
	type SellerOrder,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { formatMoney, minorToMoney } from "@hawkr/api/proto/money";
import {
	orderingAfterSalePersonalDataRemovedNotice,
	orderingAfterSaleSellerDeadlinePassed,
	orderingAfterSaleSellerSuspended,
	orderingNotReceivedReportApproveAction,
	orderingNotReceivedReportSellerTitle,
	orderingReturnReason,
	orderingReturnReasonSellerDeadlinePassed,
	orderingReturnReasonSellerReplyNotice,
	orderingReturnRequestApproveAction,
	orderingReturnRequestConfirmDeadlinePassed,
	orderingReturnRequestConfirmReceiptAction,
	orderingReturnRequestConfirmWarning,
	orderingReturnRequestExtendAction,
	orderingReturnRequestRefundWithoutReturnAction,
	orderingReturnRequestRejectAction,
	orderingReturnRequestSellerConfirmDeadline,
	orderingReturnRequestSellerTitle,
	orderingReturnRequestShippedBackTitle,
} from "@hawkr/ui-text/keys";
import { useLocale, useTranslations } from "next-intl";
import * as React from "react";
import Button from "@/components/ui/Button";
import { AfterSaleEvidenceGrid } from "@/features/after-sales/components/AfterSaleEvidenceGrid";
import AfterSaleSubmitError from "@/features/after-sales/components/AfterSaleSubmitError";
import { ReturnLabelLink } from "@/features/after-sales/components/ReturnLabelLink";
import {
	afterSaleStatusText,
	afterSaleTypeKey,
} from "@/features/after-sales/presentation";
import {
	addressText,
	carrierText,
	formatOrderTime,
} from "@/features/orders/components/orderPresentation";
import {
	useAfterSaleCapability,
	useApproveNotReceivedReport,
	useExtendReturnConfirmation,
	useRefreshSellerAfterSales,
	useRefundReturnWithoutShipping,
} from "@/lib/hooks/useAfterSales";
import { optionalText, useUiText } from "@/lib/i18n/ui-text";
import {
	isBefore,
	refundableMinor,
	sellerActions,
} from "@/lib/orders/after-sale";
import {
	ApproveReturnDialog,
	ConfirmActionDialog,
	ConfirmReceiptDialog,
	RejectDialog,
} from "./AfterSaleDialogs";

export default function AfterSaleSellerSection({
	order,
	onMutated,
}: {
	order: SellerOrder;
	onMutated?: () => void;
}) {
	if (order.afterSales.length === 0) return null;
	const noticeId = order.afterSales.find(
		(entry) => entry.personalDataClearedAt !== undefined,
	)?.id;
	return (
		<>
			{order.afterSales.map((entry) => (
				<AfterSaleCard
					key={entry.id}
					order={order}
					entry={entry}
					showRemovedNotice={entry.id === noticeId}
					onMutated={onMutated}
				/>
			))}
		</>
	);
}

type OpenDialog =
	| "approve"
	| "reject"
	| "refund"
	| "approveReport"
	| "receipt"
	| null;

function AfterSaleCard({
	order,
	entry,
	showRemovedNotice,
	onMutated,
}: {
	order: SellerOrder;
	entry: AfterSale;
	showRemovedNotice: boolean;
	onMutated?: () => void;
}) {
	const t = useTranslations("afterSales");
	const ut = useUiText();
	const locale = useLocale();
	const capability = useAfterSaleCapability();
	const [dialog, setDialog] = React.useState<OpenDialog>(null);
	const extend = useExtendReturnConfirmation();
	const refresh = useRefreshSellerAfterSales();
	const now = Date.now();
	const actions = sellerActions(entry, {
		canHandle: capability.canHandle,
		now,
	});
	const detail = entry.detail;
	const payable = order.amounts?.payableAmount;
	const currency = payable?.currencyCode ?? "TWD";
	const refundable = refundableMinor(payable, order.refunds);
	const disabled = capability.suspended;
	const close = () => {
		setDialog(null);
		onMutated?.();
	};
	const title = () => {
		if (
			detail.case === "returnRequest" &&
			detail.value.status === ReturnRequestStatus.REQUESTED
		) {
			return ut(
				orderingReturnRequestSellerTitle({
					time: formatOrderTime(detail.value.respondDueAt),
				}),
			);
		}
		if (
			detail.case === "notReceivedReport" &&
			detail.value.status === NotReceivedReportStatus.REPORTED
		) {
			return ut(
				orderingNotReceivedReportSellerTitle({
					time: formatOrderTime(detail.value.respondDueAt),
				}),
			);
		}
		return `${t(afterSaleTypeKey(entry.type))} · ${afterSaleStatusText(ut, entry, "seller")}`;
	};
	const respondExpired =
		(detail.case === "returnRequest" &&
			detail.value.status === ReturnRequestStatus.REQUESTED &&
			!isBefore(detail.value.respondDueAt, now)) ||
		(detail.case === "notReceivedReport" &&
			detail.value.status === NotReceivedReportStatus.REPORTED &&
			!isBefore(detail.value.respondDueAt, now));
	const confirmExpired =
		detail.case === "returnRequest" &&
		detail.value.status === ReturnRequestStatus.SHIPPED_BACK &&
		!isBefore(detail.value.confirmDueAt, now);
	const anyAction = Object.values(actions).some(Boolean);
	const shipment = order.shipments[0];

	return (
		<section className="seller-card">
			<header className="seller-card__head">
				<h2>{title()}</h2>
			</header>
			<div className="flex flex-col gap-2 text-sm">
				{detail.case === "returnRequest" ? (
					<>
						{detail.value.status === ReturnRequestStatus.REQUESTED &&
						!respondExpired ? (
							<p className="m-0">
								{optionalText(
									ut,
									orderingReturnReasonSellerReplyNotice(detail.value.reason, {
										time: formatOrderTime(detail.value.respondDueAt),
									}),
								)}
							</p>
						) : null}
						<p className="m-0">
							{t("requestReason")}{" "}
							{optionalText(ut, orderingReturnReason(detail.value.reason))}
						</p>
						{detail.value.description ? (
							<p className="m-0 whitespace-pre-wrap break-words">
								{detail.value.description}
							</p>
						) : null}
						<EvidencePhotos
							photos={detail.value.evidence}
							role={AfterSaleEvidenceRole.BUYER_CLAIM}
						/>
						<EvidencePhotos
							photos={detail.value.evidence}
							role={AfterSaleEvidenceRole.SELLER_INSPECTION}
							title={t("inspectionPhotos")}
						/>
						{detail.value.returnAddress ? (
							<p className="m-0 break-words text-hk-muted">
								{t("returnAddressTitle")}{" "}
								{[
									detail.value.returnAddress.receiverName,
									detail.value.returnAddress.receiverPhone,
									addressText(detail.value.returnAddress.address, locale),
								]
									.filter(Boolean)
									.join(" ")}
							</p>
						) : null}
						{detail.value.returnLabelUrl ? (
							<ReturnLabelLink url={detail.value.returnLabelUrl} />
						) : null}
						{!detail.value.shippedBackAt &&
						detail.value.returnCarrier !== Carrier.UNSPECIFIED ? (
							<p className="m-0">
								{t("returnLabelTracking", {
									carrier: carrierText(ut, {
										carrier: detail.value.returnCarrier,
										carrierName: detail.value.returnCarrierName,
									}),
									trackingNo: detail.value.returnTrackingNo,
								})}
							</p>
						) : null}
						{detail.value.shippedBackAt ? (
							<p className="m-0 font-semibold">
								{ut(
									orderingReturnRequestShippedBackTitle({
										carrier: carrierText(ut, {
											carrier: detail.value.returnCarrier,
											carrierName: detail.value.returnCarrierName,
										}),
										trackingNo: detail.value.returnTrackingNo,
										time: formatOrderTime(detail.value.shippedBackAt),
									}),
								)}
							</p>
						) : null}
						{detail.value.status === ReturnRequestStatus.SHIPPED_BACK &&
						!confirmExpired ? (
							<p className="m-0">
								{ut(
									orderingReturnRequestSellerConfirmDeadline({
										time: formatOrderTime(detail.value.confirmDueAt),
									}),
								)}
							</p>
						) : null}
						{detail.value.rejectReason ? (
							<p className="m-0 break-words">{detail.value.rejectReason}</p>
						) : null}
						{detail.value.shortRefundReason ? (
							<p className="m-0 break-words">
								{detail.value.shortRefundReason}
							</p>
						) : null}
					</>
				) : detail.case === "notReceivedReport" ? (
					<>
						{detail.value.description ? (
							<p className="m-0 whitespace-pre-wrap break-words">
								{detail.value.description}
							</p>
						) : null}
						{shipment ? (
							<p className="m-0">
								{t("shipmentTracking", {
									carrier: carrierText(ut, shipment),
									trackingNo: shipment.trackingNo,
								})}
							</p>
						) : null}
						{detail.value.rejectReason ? (
							<p className="m-0 break-words">{detail.value.rejectReason}</p>
						) : null}
					</>
				) : null}
				{showRemovedNotice ? (
					<p className="m-0 text-hk-muted">
						{ut(orderingAfterSalePersonalDataRemovedNotice())}
					</p>
				) : null}
				{respondExpired ? (
					<p className="m-0" role="status">
						{detail.case === "returnRequest"
							? optionalText(
									ut,
									orderingReturnReasonSellerDeadlinePassed(detail.value.reason),
								)
							: ut(orderingAfterSaleSellerDeadlinePassed())}
					</p>
				) : null}
				{confirmExpired ? (
					<p className="m-0" role="status">
						{ut(orderingReturnRequestConfirmDeadlinePassed())}
					</p>
				) : null}
				{anyAction && disabled ? (
					<p className="m-0 text-danger-700" role="alert">
						{ut(orderingAfterSaleSellerSuspended())}
					</p>
				) : null}
			</div>
			{anyAction ? (
				<div className="mt-3 flex flex-wrap justify-end gap-2">
					{actions.rejectReturn || actions.rejectNotReceived ? (
						<Button
							size="sm"
							variant="bordered"
							color="default"
							disabled={disabled}
							onClick={() => setDialog("reject")}
						>
							{ut(orderingReturnRequestRejectAction())}
						</Button>
					) : null}
					{actions.refundWithoutReturn ? (
						<Button
							size="sm"
							variant="bordered"
							color="default"
							disabled={disabled}
							onClick={() => setDialog("refund")}
						>
							{ut(orderingReturnRequestRefundWithoutReturnAction())}
						</Button>
					) : null}
					{actions.approveReturn ? (
						<Button
							size="sm"
							disabled={disabled}
							onClick={() => setDialog("approve")}
						>
							{ut(orderingReturnRequestApproveAction())}
						</Button>
					) : null}
					{actions.approveNotReceived ? (
						<Button
							size="sm"
							disabled={disabled}
							onClick={() => setDialog("approveReport")}
						>
							{ut(orderingNotReceivedReportApproveAction())}
						</Button>
					) : null}
					{actions.extendConfirmation ? (
						<Button
							size="sm"
							variant="bordered"
							color="default"
							disabled={disabled || extend.isPending}
							isLoading={extend.isPending}
							loadingLabel={t("submitting")}
							onClick={() =>
								extend.mutate(entry.id, { onSuccess: () => onMutated?.() })
							}
						>
							{ut(orderingReturnRequestExtendAction())}
						</Button>
					) : null}
					{actions.confirmReceipt ? (
						<Button
							size="sm"
							disabled={disabled}
							onClick={() => setDialog("receipt")}
						>
							{ut(orderingReturnRequestConfirmReceiptAction())}
						</Button>
					) : null}
				</div>
			) : null}
			<AfterSaleSubmitError
				error={extend.error}
				onRefresh={() => {
					extend.reset();
					void refresh();
				}}
			/>
			{dialog === "approve" && detail.case === "returnRequest" ? (
				<ApproveReturnDialog
					returnRequestId={entry.id}
					reason={detail.value.reason}
					onClose={close}
				/>
			) : null}
			{dialog === "reject" ? (
				<RejectDialog
					target={detail.case === "returnRequest" ? "return" : "notReceived"}
					id={entry.id}
					onClose={close}
				/>
			) : null}
			{dialog === "refund" ? (
				<RefundWithoutReturnDialog
					id={entry.id}
					amount={formatMoney(minorToMoney(currency, refundable))}
					onClose={close}
				/>
			) : null}
			{dialog === "approveReport" ? (
				<ApproveReportDialog
					id={entry.id}
					amount={formatMoney(minorToMoney(currency, refundable))}
					onClose={close}
				/>
			) : null}
			{dialog === "receipt" ? (
				<ConfirmReceiptDialog
					returnRequestId={entry.id}
					currency={currency}
					refundable={refundable}
					onClose={close}
				/>
			) : null}
		</section>
	);
}

function EvidencePhotos({
	photos,
	role,
	title,
}: {
	photos: readonly AfterSaleEvidence[];
	role: AfterSaleEvidenceRole;
	title?: string;
}) {
	const shown = photos.filter((photo) => photo.role === role);
	if (shown.length === 0) return null;
	return (
		<>
			{title ? <p className="m-0 font-semibold">{title}</p> : null}
			<AfterSaleEvidenceGrid photos={shown} />
		</>
	);
}

function RefundWithoutReturnDialog({
	id,
	amount,
	onClose,
}: {
	id: string;
	amount: string;
	onClose: () => void;
}) {
	const t = useTranslations("afterSales");
	const ut = useUiText();
	const refund = useRefundReturnWithoutShipping();
	return (
		<ConfirmActionDialog
			title={t("confirmRefundTitle")}
			body={ut(orderingReturnRequestConfirmWarning({ amount }))}
			submitLabel={ut(orderingReturnRequestRefundWithoutReturnAction())}
			mutation={refund}
			onConfirm={() => refund.mutate(id, { onSuccess: onClose })}
			onClose={onClose}
		/>
	);
}

function ApproveReportDialog({
	id,
	amount,
	onClose,
}: {
	id: string;
	amount: string;
	onClose: () => void;
}) {
	const t = useTranslations("afterSales");
	const ut = useUiText();
	const approve = useApproveNotReceivedReport();
	return (
		<ConfirmActionDialog
			title={t("confirmRefundTitle")}
			body={ut(orderingReturnRequestConfirmWarning({ amount }))}
			submitLabel={ut(orderingNotReceivedReportApproveAction())}
			mutation={approve}
			onConfirm={() => approve.mutate(id, { onSuccess: onClose })}
			onClose={onClose}
		/>
	);
}
