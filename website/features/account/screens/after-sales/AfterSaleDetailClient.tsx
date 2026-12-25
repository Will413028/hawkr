"use client";

import { timestampMs } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError } from "@connectrpc/connect";
import {
	type AfterSale,
	AfterSaleEvidenceRole,
	NotReceivedReportStatus,
	type ReturnRequest,
	ReturnRequestStatus,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import {
	orderingAfterSalePersonalDataRemovedNotice,
	orderingAfterSaleRejectedNotice,
	orderingAfterSaleReplyDeadlineNotice,
	orderingAfterSaleWithdrawAction,
	orderingAfterSaleWithdrawConfirm,
	orderingAfterSaleWithdrawnNotice,
	orderingReturnReason,
	orderingReturnReasonBuyerReplyNotice,
	orderingReturnRequestConfirmDeadlineNotice,
	orderingReturnRequestLapsedNotice,
	orderingReturnRequestShipByBanner,
	orderingReturnShippingPayer,
} from "@hawkr/ui-text/keys";
import { useLocale, useTranslations } from "next-intl";
import * as React from "react";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import { Dialog } from "@/components/ui";
import Button from "@/components/ui/Button";
import { AfterSaleEvidenceGrid } from "@/features/after-sales/components/AfterSaleEvidenceGrid";
import { AfterSaleProgress } from "@/features/after-sales/components/AfterSaleProgress";
import AfterSaleSubmitError from "@/features/after-sales/components/AfterSaleSubmitError";
import { ReturnLabelLink } from "@/features/after-sales/components/ReturnLabelLink";
import ShipmentForm from "@/features/after-sales/components/ShipmentForm";
import {
	afterSaleStatusText,
	afterSaleTypeKey,
} from "@/features/after-sales/presentation";
import {
	addressText,
	carrierText,
	formatOrderTime,
	refundDetailText,
	refundLines,
} from "@/features/orders/components/orderPresentation";
import { actionErrorText } from "@/lib/connect/error-text";
import {
	useBuyerAfterSale,
	useRefreshBuyerAfterSales,
	useWithdrawAfterSale,
} from "@/lib/hooks/useAfterSales";
import {
	optionalText,
	useDefaultErrorText,
	useUiText,
} from "@/lib/i18n/ui-text";
import { buyerActions, daysLeft } from "@/lib/orders/after-sale";

export default function AfterSaleDetailClient({
	afterSaleId,
}: {
	afterSaleId: string;
}) {
	const t = useTranslations("afterSales");
	const defaults = useDefaultErrorText();
	const { afterSale, loading, error, retry } = useBuyerAfterSale(afterSaleId);

	const back = (
		<Button
			href="/account/after-sales"
			variant="bordered"
			color="default"
			size="sm"
		>
			{t("backToList")}
		</Button>
	);

	if (!afterSale) {
		const notFound =
			error instanceof ConnectError && error.code === Code.NotFound;
		return (
			<SellerPageShell
				title={notFound ? t("notFound") : t("title")}
				actions={back}
			>
				{loading ? (
					<p className="text-sm text-foreground-soft">{t("loading")}</p>
				) : error && !notFound ? (
					<div role="alert" className="flex flex-wrap items-center gap-3">
						<span className="text-sm text-danger-700">
							{actionErrorText(error, defaults)}
						</span>
						<Button
							size="sm"
							variant="bordered"
							color="default"
							onClick={() => void retry()}
						>
							{t("retry")}
						</Button>
					</div>
				) : null}
			</SellerPageShell>
		);
	}

	return <Detail entry={afterSale} back={back} />;
}

const CARD = "rounded-hkui-lg border border-divider bg-content1 p-5";

function Detail({ entry, back }: { entry: AfterSale; back: React.ReactNode }) {
	const t = useTranslations("afterSales");
	const ut = useUiText();
	const [withdrawing, setWithdrawing] = React.useState(false);
	const now = Date.now();
	const actions = buyerActions(entry, now);
	const detail = entry.detail;
	const removed = entry.personalDataClearedAt !== undefined;
	const removedNotice = (
		<p className="m-0 text-sm text-foreground-soft">
			{ut(orderingAfterSalePersonalDataRemovedNotice())}
		</p>
	);

	return (
		<SellerPageShell
			title={t(afterSaleTypeKey(entry.type))}
			subtitle={
				<>
					{entry.orderNo} ·{" "}
					<span className="rounded-full bg-default-100 px-2.5 py-1 text-xs font-semibold">
						{afterSaleStatusText(ut, entry, "buyer")}
					</span>
				</>
			}
			actions={back}
		>
			<div className="flex flex-col gap-4">
				<AfterSaleProgress entry={entry} />
				<StateNotice entry={entry} now={now} />
				{detail.case === "returnRequest" ? (
					<ReturnSections
						request={detail.value}
						canShip={actions.shipBack}
						returnRequestId={entry.id}
					/>
				) : null}
				<section className={CARD}>
					<h2 className="m-0 mb-3 text-base font-semibold">
						{t("yourRequest")}
					</h2>
					{detail.case === "returnRequest" ? (
						<div className="flex flex-col gap-2 text-sm">
							<p className="m-0">
								{t("requestReason")}{" "}
								{optionalText(ut, orderingReturnReason(detail.value.reason))}
							</p>
							{removed ? (
								removedNotice
							) : (
								<>
									{detail.value.description ? (
										<p className="m-0 whitespace-pre-wrap break-words">
											{detail.value.description}
										</p>
									) : null}
									<AfterSaleEvidenceGrid
										photos={detail.value.evidence.filter(
											(photo) =>
												photo.role === AfterSaleEvidenceRole.BUYER_CLAIM,
										)}
									/>
									{detail.value.evidence.some(
										(photo) =>
											photo.role === AfterSaleEvidenceRole.SELLER_INSPECTION,
									) ? (
										<>
											<p className="m-0 font-semibold">
												{t("inspectionPhotos")}
											</p>
											<AfterSaleEvidenceGrid
												photos={detail.value.evidence.filter(
													(photo) =>
														photo.role ===
														AfterSaleEvidenceRole.SELLER_INSPECTION,
												)}
											/>
										</>
									) : null}
								</>
							)}
						</div>
					) : detail.case === "notReceivedReport" && removed ? (
						removedNotice
					) : detail.case === "notReceivedReport" &&
						detail.value.description ? (
						<p className="m-0 whitespace-pre-wrap break-words text-sm">
							{detail.value.description}
						</p>
					) : null}
				</section>
				<div className="flex flex-wrap justify-end gap-2">
					<Button
						href={`/account/orders/${entry.orderNo}`}
						variant="bordered"
						color="default"
					>
						{t("backToOrder")}
					</Button>
					{actions.withdraw ? (
						<Button
							variant="bordered"
							color="default"
							onClick={() => setWithdrawing(true)}
						>
							{ut(orderingAfterSaleWithdrawAction())}
						</Button>
					) : null}
				</div>
			</div>
			{withdrawing ? (
				<WithdrawDialog
					afterSaleId={entry.id}
					onClose={() => setWithdrawing(false)}
				/>
			) : null}
		</SellerPageShell>
	);
}

function StateNotice({ entry, now }: { entry: AfterSale; now: number }) {
	const ut = useUiText();
	const detail = entry.detail;
	const lines: string[] = [];
	if (detail.case === "returnRequest") {
		const request = detail.value;
		switch (request.status) {
			case ReturnRequestStatus.REQUESTED: {
				const notice = optionalText(
					ut,
					orderingReturnReasonBuyerReplyNotice(request.reason, {
						time: formatOrderTime(request.respondDueAt),
					}),
				);
				if (notice) lines.push(notice);
				break;
			}
			case ReturnRequestStatus.APPROVED:
				if (request.shipBackDueAt && timestampMs(request.shipBackDueAt) > now) {
					lines.push(
						ut(
							orderingReturnRequestShipByBanner({
								time: formatOrderTime(request.shipBackDueAt),
								days: daysLeft(request.shipBackDueAt, now),
							}),
						),
					);
				}
				break;
			case ReturnRequestStatus.SHIPPED_BACK:
				lines.push(
					ut(
						orderingReturnRequestConfirmDeadlineNotice({
							time: formatOrderTime(request.confirmDueAt),
						}),
					),
				);
				break;
			case ReturnRequestStatus.RECEIVED:
				lines.push(
					...refundLines(ut, request.refund, request.shortRefundReason),
				);
				break;
			case ReturnRequestStatus.REJECTED:
				lines.push(
					ut(orderingAfterSaleRejectedNotice({ reason: request.rejectReason })),
				);
				break;
			case ReturnRequestStatus.WITHDRAWN:
				lines.push(ut(orderingAfterSaleWithdrawnNotice()));
				break;
			case ReturnRequestStatus.LAPSED:
				lines.push(ut(orderingReturnRequestLapsedNotice()));
				break;
		}
	} else if (detail.case === "notReceivedReport") {
		const report = detail.value;
		switch (report.status) {
			case NotReceivedReportStatus.REPORTED:
				lines.push(
					ut(
						orderingAfterSaleReplyDeadlineNotice({
							time: formatOrderTime(report.respondDueAt),
						}),
					),
				);
				break;
			case NotReceivedReportStatus.APPROVED:
				if (report.refund) lines.push(refundDetailText(ut, report.refund));
				break;
			case NotReceivedReportStatus.REJECTED:
				lines.push(
					ut(orderingAfterSaleRejectedNotice({ reason: report.rejectReason })),
				);
				break;
			case NotReceivedReportStatus.WITHDRAWN:
				lines.push(ut(orderingAfterSaleWithdrawnNotice()));
				break;
		}
	}
	if (lines.length === 0) return null;
	return (
		<section className={CARD} role="status">
			{lines.map((line) => (
				<p key={line} className="m-0 break-words text-sm">
					{line}
				</p>
			))}
		</section>
	);
}

function ReturnSections({
	request,
	canShip,
	returnRequestId,
}: {
	request: ReturnRequest;
	canShip: boolean;
	returnRequestId: string;
}) {
	const t = useTranslations("afterSales");
	const ut = useUiText();
	const locale = useLocale();
	const [copied, setCopied] = React.useState(false);
	const to = request.returnAddress;
	const toText = to
		? [to.receiverName, to.receiverPhone, addressText(to.address, locale)]
				.filter(Boolean)
				.join(" ")
		: "";
	const payer = optionalText(
		ut,
		orderingReturnShippingPayer(request.shippingPayer),
	);
	const copy = async () => {
		try {
			await navigator.clipboard.writeText(toText);
			setCopied(true);
		} catch {
			setCopied(false);
		}
	};

	return (
		<>
			{to && canShip ? (
				<section className={`${CARD} flex flex-col gap-3`}>
					<p className="m-0 flex flex-wrap items-center gap-2 text-sm">
						<strong>{t("shipTo")}</strong>
						<span className="break-words">{toText}</span>
						<Button
							size="sm"
							variant="bordered"
							color="default"
							onClick={() => void copy()}
						>
							{copied ? t("copied") : t("copy")}
						</Button>
					</p>
					{payer ? (
						<p className="m-0 text-sm">{t("shippingPayer", { payer })}</p>
					) : null}
					{request.returnLabelUrl ? (
						<>
							<ReturnLabelLink url={request.returnLabelUrl} />
							<p className="m-0 text-sm">
								{t("returnLabelTracking", {
									carrier: carrierText(ut, {
										carrier: request.returnCarrier,
										carrierName: request.returnCarrierName,
									}),
									trackingNo: request.returnTrackingNo,
								})}
							</p>
						</>
					) : null}
					<ShipmentForm
						returnRequestId={returnRequestId}
						fromLabel={request.returnLabelUrl !== ""}
					/>
				</section>
			) : null}
			{request.shippedBackAt ? (
				<section className={CARD}>
					<h2 className="m-0 mb-2 text-base font-semibold">{t("shipment")}</h2>
					<p className="m-0 text-sm">
						{carrierText(ut, {
							carrier: request.returnCarrier,
							carrierName: request.returnCarrierName,
						})}{" "}
						{request.returnTrackingNo}
					</p>
				</section>
			) : null}
		</>
	);
}

function WithdrawDialog({
	afterSaleId,
	onClose,
}: {
	afterSaleId: string;
	onClose: () => void;
}) {
	const t = useTranslations("afterSales");
	const ut = useUiText();
	const withdraw = useWithdrawAfterSale();
	const refresh = useRefreshBuyerAfterSales();
	const busy = withdraw.isPending || withdraw.isSuccess;

	return (
		<Dialog
			open
			onClose={() => {
				if (!withdraw.isPending) onClose();
			}}
			isDismissable={!withdraw.isPending}
			title={ut(orderingAfterSaleWithdrawAction())}
			className="max-sm:max-w-full"
		>
			<div className="flex flex-col gap-3">
				<p className="m-0 text-sm">{ut(orderingAfterSaleWithdrawConfirm())}</p>
				<AfterSaleSubmitError
					error={withdraw.error}
					onRefresh={() => {
						withdraw.reset();
						void refresh();
					}}
				/>
				<div className="flex justify-end gap-2">
					<Button
						variant="bordered"
						color="default"
						onClick={onClose}
						disabled={withdraw.isPending}
					>
						{t("withdrawKeep")}
					</Button>
					<Button
						disabled={busy}
						isLoading={withdraw.isPending}
						loadingLabel={t("submitting")}
						onClick={() =>
							withdraw.mutate(afterSaleId, { onSuccess: () => onClose() })
						}
					>
						{ut(orderingAfterSaleWithdrawAction())}
					</Button>
				</div>
			</div>
		</Dialog>
	);
}
