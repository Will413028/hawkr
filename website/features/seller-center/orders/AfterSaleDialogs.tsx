"use client";

import { fieldMessage } from "@hawkr/api/connect/submit";
import {
	Carrier,
	type ReturnReason,
	ReturnShippingPayer,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import {
	currencyDecimals,
	formatMoney,
	type MoneyValue,
	minorToMoney,
} from "@hawkr/api/proto/money";
import { goTrimmedRuneCount } from "@hawkr/api/text/server-text";
import {
	orderingNotReceivedReportRejectHint,
	orderingReturnRequestApproveAction,
	orderingReturnRequestConfirmSubmitAction,
	orderingReturnRequestConfirmWarning,
	orderingReturnRequestRejectAction,
	orderingReturnShippingPayerSellerLabel,
	orderingSellerRefundAction,
	orderingSellerRefundConfirmAction,
	orderingSellerRefundNote,
} from "@hawkr/ui-text/keys";
import {
	ORDERING_CONFIRM_RETURN_RECEIPT_REQUEST_SHORT_REFUND_REASON_MAX_RUNES as DEDUCTION_MAX,
	ORDERING_REFUND_SELLER_ORDER_REQUEST_REASON_MAX_RUNES as REFUND_REASON_MAX,
	ORDERING_REJECT_RETURN_REQUEST_REQUEST_REASON_MAX_RUNES as REJECT_MAX,
} from "@hawkr/ui-text/limits";
import { useTranslations } from "next-intl";
import * as React from "react";
import { AddressFields } from "@/components/shared/address/AddressFields";
import { Dialog, Input, Textarea } from "@/components/ui";
import Button from "@/components/ui/Button";
import {
	AfterSalePhotoUploader,
	type StagedPhoto,
} from "@/features/after-sales/components/AfterSalePhotoUploader";
import AfterSaleSubmitError from "@/features/after-sales/components/AfterSaleSubmitError";
import {
	EMPTY_CARRIER_VALUE,
	missingCarrierFields,
} from "@/features/after-sales/components/CarrierFields";
import {
	type StagedLabel,
	uploadAfterSaleEvidence,
} from "@/features/after-sales/evidenceUpload";
import {
	useApproveReturnRequest,
	useConfirmReturnReceipt,
	useRefreshSellerAfterSales,
	useRefundSellerOrder,
	useRejectNotReceivedReport,
	useRejectReturnRequest,
} from "@/lib/hooks/useAfterSales";
import { useSellerSelf } from "@/lib/hooks/useSellerSelf";
import { optionalText, useUiText } from "@/lib/i18n/ui-text";
import {
	AFTER_SALE_PHOTO_LIMIT,
	sellerMayReject,
} from "@/lib/orders/after-sale";
import { afterSaleFailure } from "@/lib/orders/after-sale-error";
import {
	parseAmountMinor,
	sellerRefundProblems,
	shortRefundProblems,
} from "@/lib/orders/refund-input";
import { SELLER_COUNTRY_REGION_CODE } from "@/lib/seller/seller-region";
import { useSellerDataScope } from "@/lib/seller-data/scope";
import { ReturnLabelFields } from "./ReturnLabelFields";
import type { RefundLedger } from "./useRefundLedger";

function fieldsOf(error: unknown) {
	const failure = error ? afterSaleFailure(error) : null;
	return failure?.kind === "fields" ? failure.fields : {};
}

interface Mutation {
	isPending: boolean;
	isSuccess: boolean;
	error: unknown;
	reset: () => void;
}

function ActionDialog({
	title,
	submitLabel,
	mutation,
	onSubmit,
	onClose,
	shownFields,
	blocked = false,
	onRefresh,
	children,
}: {
	title: string;
	submitLabel: string;
	mutation: Mutation;
	onSubmit: () => void;
	onClose: () => void;
	shownFields?: readonly string[];
	blocked?: boolean;
	onRefresh?: () => void;
	children: React.ReactNode;
}) {
	const t = useTranslations("afterSales");
	const refresh = useRefreshSellerAfterSales();
	const busy = mutation.isPending || mutation.isSuccess;
	return (
		<Dialog
			open
			onClose={() => {
				if (!mutation.isPending) onClose();
			}}
			isDismissable={!mutation.isPending}
			title={title}
			className="max-sm:max-w-full"
		>
			<form
				noValidate
				className="flex flex-col gap-3"
				onSubmit={(event) => {
					event.preventDefault();
					if (!busy && !blocked) onSubmit();
				}}
			>
				{children}
				<AfterSaleSubmitError
					error={mutation.error}
					onRefresh={
						onRefresh ??
						(() => {
							mutation.reset();
							void refresh();
						})
					}
					shownFields={shownFields}
				/>
				<div className="flex justify-end gap-2">
					<Button
						type="button"
						variant="bordered"
						color="default"
						onClick={onClose}
						disabled={mutation.isPending}
					>
						{t("cancel")}
					</Button>
					<Button
						type="submit"
						disabled={busy || blocked}
						isLoading={mutation.isPending}
						loadingLabel={t("submitting")}
					>
						{submitLabel}
					</Button>
				</div>
			</form>
		</Dialog>
	);
}

export function ConfirmActionDialog({
	title,
	body,
	submitLabel,
	mutation,
	onConfirm,
	onClose,
}: {
	title: string;
	body: string;
	submitLabel: string;
	mutation: Mutation;
	onConfirm: () => void;
	onClose: () => void;
}) {
	return (
		<ActionDialog
			title={title}
			submitLabel={submitLabel}
			mutation={mutation}
			onSubmit={onConfirm}
			onClose={onClose}
		>
			<p className="m-0 text-sm">{body}</p>
		</ActionDialog>
	);
}

export function ApproveReturnDialog({
	returnRequestId,
	reason,
	onClose,
}: {
	returnRequestId: string;
	reason: ReturnReason;
	onClose: () => void;
}) {
	const t = useTranslations("afterSales");
	const ut = useUiText();
	const approve = useApproveReturnRequest();
	const { data: self } = useSellerSelf();
	const store = self?.store;
	const stored =
		store?.address?.regionCode === SELLER_COUNTRY_REGION_CODE
			? store.address
			: undefined;
	const [edited, setEdited] = React.useState<{
		name?: string;
		phone?: string;
		area?: { county: string; town: string };
		line?: string;
	}>({});
	const name = edited.name ?? (store?.contactName || store?.storeName || "");
	const phone =
		edited.phone ?? (store?.contactMobile || store?.contactPhone || "");
	const county = edited.area?.county ?? stored?.administrativeArea ?? "";
	const town = edited.area?.town ?? stored?.locality ?? "";
	const line = edited.line ?? stored?.addressLines.join(" ") ?? "";
	const [payer, setPayer] = React.useState(ReturnShippingPayer.SELLER);
	const [missing, setMissing] = React.useState(false);
	const choosesPayer = sellerMayReject(reason);
	const shippingPayer = choosesPayer ? payer : ReturnShippingPayer.SELLER;
	const needsLabel = shippingPayer === ReturnShippingPayer.SELLER;
	const [labelFile, setLabelFile] = React.useState<StagedLabel | null>(null);
	const [shipment, setShipment] = React.useState(EMPTY_CARRIER_VALUE);
	const [labelUploading, setLabelUploading] = React.useState(false);
	const [labelChecked, setLabelChecked] = React.useState(false);
	const fields = fieldsOf(approve.error);

	const submit = () => {
		const addressMissing =
			[name, phone, line].some((value) => value.trim() === "") ||
			!county ||
			!town;
		setMissing(addressMissing);
		setLabelChecked(true);
		let returnLabel:
			| Parameters<typeof approve.mutate>[0]["returnLabel"]
			| undefined;
		if (needsLabel) {
			const shipmentMissing = missingCarrierFields(shipment);
			if (!labelFile || shipmentMissing.carrier || shipmentMissing.trackingNo) {
				return;
			}
			returnLabel = {
				stagedToken: labelFile.token,
				carrier: shipment.carrier,
				carrierName:
					shipment.carrier === Carrier.OTHER ? shipment.carrierName : "",
				trackingNo: shipment.trackingNo,
			};
		}
		if (addressMissing) return;
		approve.mutate(
			{
				returnRequestId,
				returnAddress: {
					receiverName: name.trim(),
					receiverPhone: phone.trim(),
					address: {
						regionCode: SELLER_COUNTRY_REGION_CODE,
						administrativeArea: county,
						locality: town,
						addressLines: [line.trim()],
					},
				},
				shippingPayer,
				returnLabel,
			},
			{ onSuccess: onClose },
		);
	};

	return (
		<ActionDialog
			title={t("approveTitle")}
			submitLabel={ut(orderingReturnRequestApproveAction())}
			mutation={approve}
			onSubmit={submit}
			onClose={onClose}
			blocked={needsLabel && labelUploading}
			shownFields={[
				"return_address.receiver_name",
				"return_address.receiver_phone",
				...(needsLabel
					? [
							"return_label",
							"return_label.staged_token",
							"return_label.carrier",
							"return_label.carrier_name",
							"return_label.tracking_no",
						]
					: []),
			]}
		>
			<h3 className="m-0 text-sm font-semibold">{t("returnAddressTitle")}</h3>
			<Input
				label={t("receiverName")}
				value={name}
				onChange={(event) =>
					setEdited((current) => ({ ...current, name: event.target.value }))
				}
				errorMessage={fieldMessage(fields, "return_address.receiver_name")}
			/>
			<Input
				label={t("receiverPhone")}
				type="tel"
				value={phone}
				onChange={(event) =>
					setEdited((current) => ({ ...current, phone: event.target.value }))
				}
				errorMessage={fieldMessage(fields, "return_address.receiver_phone")}
			/>
			<AddressFields
				regionCode={SELLER_COUNTRY_REGION_CODE}
				administrativeArea={county}
				locality={town}
				administrativeAreaLabel={t("county")}
				localityLabel={t("town")}
				onChange={(next) =>
					setEdited((current) => ({
						...current,
						area: { county: next.administrativeArea, town: next.locality },
					}))
				}
			/>
			<Input
				label={t("addressLine")}
				value={line}
				onChange={(event) =>
					setEdited((current) => ({ ...current, line: event.target.value }))
				}
			/>
			{missing ? (
				<p className="m-0 text-sm text-danger-700" role="alert">
					{t("addressRequired")}
				</p>
			) : null}
			{choosesPayer ? (
				<fieldset className="m-0 flex flex-wrap gap-4 border-0 p-0 text-sm">
					<legend className="mb-1 font-semibold">{t("returnShipping")}</legend>
					{[ReturnShippingPayer.SELLER, ReturnShippingPayer.BUYER].map(
						(value) => (
							<label key={value} className="flex items-center gap-2">
								<input
									type="radio"
									name="return-shipping-payer"
									checked={payer === value}
									onChange={() => {
										setPayer(value);
										setLabelChecked(false);
									}}
									className="accent-hkui-primary"
								/>
								{optionalText(
									ut,
									orderingReturnShippingPayerSellerLabel(value),
								)}
							</label>
						),
					)}
				</fieldset>
			) : null}
			{needsLabel ? (
				<ReturnLabelFields
					file={labelFile}
					onFileChange={setLabelFile}
					shipment={shipment}
					onShipmentChange={setShipment}
					uploading={labelUploading}
					onUploadingChange={setLabelUploading}
					checked={labelChecked}
					fields={fields}
				/>
			) : null}
		</ActionDialog>
	);
}

export function RejectDialog({
	target,
	id,
	onClose,
}: {
	target: "return" | "notReceived";
	id: string;
	onClose: () => void;
}) {
	const t = useTranslations("afterSales");
	const ut = useUiText();
	const rejectReturn = useRejectReturnRequest();
	const rejectReport = useRejectNotReceivedReport();
	const mutation = target === "return" ? rejectReturn : rejectReport;
	const [reason, setReason] = React.useState("");
	const [problem, setProblem] = React.useState("");
	const serverError = fieldMessage(fieldsOf(mutation.error), "reason");
	const shown = problem || serverError;

	const submit = () => {
		const length = goTrimmedRuneCount(reason);
		if (length === 0) {
			setProblem(t("rejectReasonRequired"));
			return;
		}
		if (length > REJECT_MAX) {
			setProblem(t("textTooLong", { max: REJECT_MAX }));
			return;
		}
		if (target === "return") {
			rejectReturn.mutate(
				{ returnRequestId: id, reason },
				{ onSuccess: onClose },
			);
		} else {
			rejectReport.mutate({ reportId: id, reason }, { onSuccess: onClose });
		}
	};

	return (
		<ActionDialog
			title={t("rejectTitle")}
			submitLabel={ut(orderingReturnRequestRejectAction())}
			mutation={mutation}
			onSubmit={submit}
			onClose={onClose}
			shownFields={["reason"]}
		>
			<Textarea
				label={t("rejectReason")}
				value={reason}
				onChange={(event) => {
					setReason(event.target.value);
					setProblem("");
				}}
				description={
					target === "notReceived"
						? ut(orderingNotReceivedReportRejectHint())
						: undefined
				}
				errorMessage={shown}
				isInvalid={Boolean(shown)}
			/>
		</ActionDialog>
	);
}

function plainAmount(currency: string, minor: bigint): string {
	const decimals = currencyDecimals(currency);
	if (decimals === 0) return minor.toString();
	const text = minor.toString().padStart(decimals + 1, "0");
	return `${text.slice(0, -decimals)}.${text.slice(-decimals)}`;
}

export function ConfirmReceiptDialog({
	returnRequestId,
	currency,
	refundable,
	onClose,
}: {
	returnRequestId: string;
	currency: string;
	refundable: bigint;
	onClose: () => void;
}) {
	const t = useTranslations("afterSales");
	const ut = useUiText();
	const confirm = useConfirmReturnReceipt();
	const [partial, setPartial] = React.useState(false);
	const [text, setText] = React.useState("");
	const [reason, setReason] = React.useState("");
	const [photos, setPhotos] = React.useState<StagedPhoto[]>([]);
	const [uploading, setUploading] = React.useState(false);
	const [checked, setChecked] = React.useState(false);
	const [warned, setWarned] = React.useState<MoneyValue | null>(null);
	const money = (minor: bigint) => formatMoney(minorToMoney(currency, minor));
	const amount = partial ? parseAmountMinor(text, currency) : refundable;
	const problems = shortRefundProblems({
		amount,
		refundable,
		reason,
		photoCount: photos.length,
	});
	const shown = checked ? problems : {};
	const fields = fieldsOf(confirm.error);
	const amountError = shown.amount
		? shown.amount === "exceeds"
			? t("amountExceeds", { amount: money(refundable) })
			: shown.amount === "tooLow"
				? t("amountTooLow", {
						amount: money(refundable - refundable / BigInt(2)),
					})
				: t("amountInvalid")
		: fieldMessage(fields, "refund_amount");
	const short = amount !== undefined && amount < refundable;

	const submit = () => {
		setChecked(true);
		if (Object.keys(problems).length > 0 || amount === undefined) return;
		if (reason.trim() && goTrimmedRuneCount(reason) > DEDUCTION_MAX) return;
		if (!warned) {
			setWarned(minorToMoney(currency, amount));
			return;
		}
		confirm.mutate(
			{
				returnRequestId,
				refundAmount: warned,
				shortRefundReason: short ? reason : "",
				evidenceStagedTokens: short ? photos.map((photo) => photo.token) : [],
			},
			{ onSuccess: onClose },
		);
	};

	const change =
		<T,>(set: (value: T) => void) =>
		(value: T) => {
			set(value);
			setWarned(null);
		};

	return (
		<ActionDialog
			title={t("confirmTitle")}
			submitLabel={ut(orderingReturnRequestConfirmSubmitAction())}
			mutation={confirm}
			onSubmit={submit}
			onClose={onClose}
			blocked={uploading}
			shownFields={[
				"refund_amount",
				"short_refund_reason",
				"evidence_staged_tokens",
			]}
		>
			<p className="m-0 text-sm">
				{t("refundAmount", { amount: money(refundable) })}
			</p>
			<div className="flex flex-wrap gap-4 text-sm">
				{[false, true].map((value) => (
					<label key={String(value)} className="flex items-center gap-2">
						<input
							type="radio"
							name="refund-mode"
							checked={partial === value}
							onChange={() => {
								change(setPartial)(value);
								if (value && !text) setText(plainAmount(currency, refundable));
							}}
							className="accent-hkui-primary"
						/>
						{value ? t("refundPartial") : t("refundFull")}
					</label>
				))}
			</div>
			<Input
				aria-label={t("refundAmount", { amount: money(refundable) })}
				inputMode="decimal"
				value={partial ? text : plainAmount(currency, refundable)}
				disabled={!partial}
				onChange={(event) => change(setText)(event.target.value)}
				errorMessage={amountError}
				isInvalid={Boolean(amountError)}
			/>
			{short ? (
				<>
					<Textarea
						label={t("deductionReason")}
						value={reason}
						onChange={(event) => change(setReason)(event.target.value)}
						errorMessage={
							shown.reason
								? t("deductionReasonRequired")
								: goTrimmedRuneCount(reason) > DEDUCTION_MAX
									? t("textTooLong", { max: DEDUCTION_MAX })
									: fieldMessage(fields, "short_refund_reason")
						}
						isInvalid={Boolean(shown.reason)}
					/>
					<AfterSalePhotoUploader
						label={t("inspection")}
						value={photos}
						onChange={change(setPhotos)}
						max={AFTER_SALE_PHOTO_LIMIT}
						upload={uploadAfterSaleEvidence}
						onUploadingChange={setUploading}
						disabled={confirm.isPending}
						error={
							shown.photos
								? t("inspectionRequired")
								: fieldMessage(fields, "evidence_staged_tokens")
						}
					/>
				</>
			) : null}
			{warned ? (
				<p className="m-0 text-sm font-semibold" role="status">
					{ut(
						orderingReturnRequestConfirmWarning({
							amount: formatMoney(warned),
						}),
					)}
				</p>
			) : null}
		</ActionDialog>
	);
}

export function SellerRefundDialog({
	orderNo,
	currency,
	refundable,
	ledger,
	onClose,
}: {
	orderNo: string;
	currency: string;
	refundable: bigint;
	ledger: RefundLedger;
	onClose: () => void;
}) {
	const t = useTranslations("afterSales");
	const ut = useUiText();
	const tCancel = useTranslations("orderCancel");
	const refund = useRefundSellerOrder();
	const { actingNotice } = useSellerDataScope();
	const [partial, setPartial] = React.useState(false);
	const [text, setText] = React.useState("");
	const [reason, setReason] = React.useState("");
	const [checked, setChecked] = React.useState(false);
	const money = (minor: bigint) => formatMoney(minorToMoney(currency, minor));
	const amount = partial ? parseAmountMinor(text, currency) : refundable;
	const problems = sellerRefundProblems({ amount, refundable, reason });
	const shown = checked ? problems : {};
	const fields = fieldsOf(refund.error);
	const length = goTrimmedRuneCount(reason);
	const amountError = shown.amount
		? shown.amount === "exceeds"
			? t("amountExceeds", { amount: money(refundable) })
			: t("amountInvalid")
		: fieldMessage(fields, "amount");
	const reasonError = shown.reason
		? t("refundReasonRequired")
		: length > REFUND_REASON_MAX
			? t("textTooLong", { max: REFUND_REASON_MAX })
			: fieldMessage(fields, "reason");

	const submit = () => {
		setChecked(true);
		if (Object.keys(problems).length > 0 || amount === undefined) return;
		if (length > REFUND_REASON_MAX) return;
		const input = {
			orderNo,
			amount: minorToMoney(currency, amount),
			reason,
		};
		void ledger
			.send(input, (requestId) => refund.mutateAsync({ ...input, requestId }))
			.then((sent) => {
				if (sent) onClose();
			});
	};

	const reread = () => {
		void ledger.reread().then((read) => {
			if (read) refund.reset();
		});
	};

	return (
		<ActionDialog
			title={ut(orderingSellerRefundAction())}
			submitLabel={ut(orderingSellerRefundConfirmAction())}
			mutation={refund}
			onSubmit={submit}
			onClose={onClose}
			shownFields={["amount", "reason"]}
			blocked={ledger.blocked}
			onRefresh={reread}
		>
			<p className="m-0 text-sm">
				{t("refundAmount", { amount: money(refundable) })}
			</p>
			<div className="flex flex-wrap gap-4 text-sm">
				{[false, true].map((value) => (
					<label key={String(value)} className="flex items-center gap-2">
						<input
							type="radio"
							name="seller-refund-mode"
							checked={partial === value}
							onChange={() => {
								setPartial(value);
								if (value && !text) setText(plainAmount(currency, refundable));
							}}
							className="accent-hkui-primary"
						/>
						{value ? t("refundPartial") : t("refundFull")}
					</label>
				))}
			</div>
			<Input
				aria-label={t("refundAmount", { amount: money(refundable) })}
				inputMode="decimal"
				value={partial ? text : plainAmount(currency, refundable)}
				disabled={!partial}
				onChange={(event) => setText(event.target.value)}
				errorMessage={amountError}
				isInvalid={Boolean(amountError)}
			/>
			<Textarea
				label={t("refundReason")}
				value={reason}
				onChange={(event) => setReason(event.target.value)}
				description={`${length}/${REFUND_REASON_MAX}`}
				errorMessage={reasonError}
				isInvalid={Boolean(reasonError)}
			/>
			<p className="m-0 text-sm">{ut(orderingSellerRefundNote())}</p>
			{actingNotice ? <p className="m-0 text-sm">{actingNotice}</p> : null}
			{ledger.unread && !refund.error ? (
				<div className="flex flex-wrap items-center gap-3" role="alert">
					<span className="text-sm text-danger-700">
						{tCancel("unknownResult")}
					</span>
					<Button
						type="button"
						size="sm"
						variant="bordered"
						color="default"
						onClick={reread}
					>
						{tCancel("refresh")}
					</Button>
				</div>
			) : null}
		</ActionDialog>
	);
}
