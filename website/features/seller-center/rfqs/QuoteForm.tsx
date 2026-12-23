"use client";

import { errorText } from "@hawkr/api/connect/errors";
import { fieldMessage, submitError } from "@hawkr/api/connect/submit";
import type { GetSellerPublicationResponse } from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import {
	formatMoney,
	minorToMoney,
	moneyToMinor,
} from "@hawkr/api/proto/money";
import { useTranslations } from "next-intl";
import * as React from "react";
import { DatePicker, Dialog, Input, Select, Textarea } from "@/components/ui";
import Button from "@/components/ui/Button";
import { formatTaipeiDateTime } from "@/lib/date/taipei";
import {
	type SubmitQuoteInput,
	useSellerRfqCommands,
} from "@/lib/hooks/useSellerRfqs";
import {
	useVersionConflict,
	VERSION_CONFLICT_RELOAD_FAILED,
} from "@/lib/hooks/useVersionConflict";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { useNotificationToast } from "@/lib/notifications/toast-context";
import { isUnknownOutcome, provesNotApplied } from "./outcome";
import { calendarDateText } from "./presentation";
import QuoteLine from "./QuoteLine";
import {
	dateParts,
	estimatedValidUntil,
	initialQuoteForm,
	localIsoDate,
	matchesSubmitted,
	NOTE_LIMIT,
	parseAmount,
	type QuoteDraft,
	type QuoteFormError,
	type QuoteFormValues,
	quoteOfDraft,
	readQuoteForm,
	VALID_DAY_CHOICES,
} from "./quoteInput";
import { budgetCurrency, isNewerVersion, outsideBudget } from "./rfqModel";
import { unitPriceText } from "./unitPrice";

interface Props {
	detail: GetSellerPublicationResponse;
	currency: string;
	unit: string;
	itemName: string;
	revising: boolean;
	reload: () => Promise<GetSellerPublicationResponse>;
	onHold: () => void;
	onSent: () => void;
	onNotice: (message: string) => void;
	onCancel?: () => void;
}

function basisOf(detail: GetSellerPublicationResponse) {
	return {
		publicationId: detail.publication?.publicationId ?? "",
		expectedPublicationVersion: detail.publication?.publicationVersion ?? "",
		expectedSellerFacingPayloadHash:
			detail.publication?.sellerFacingPayloadHash ?? "",
		expectedSellerResponseVersion:
			detail.latestResponse?.sellerResponseVersion ?? "",
	};
}

export default function QuoteForm({
	detail,
	currency,
	unit,
	itemName,
	revising,
	reload,
	onHold,
	onSent,
	onNotice,
	onCancel,
}: Props) {
	const t = useTranslations("sellerRfqs");
	const defaults = useDefaultErrorText();
	const toast = useNotificationToast();
	const { submit } = useSellerRfqCommands();
	const rfq = detail.sellerFacingPayload;
	const previous = detail.latestResponse?.quote;
	const [initial] = React.useState(() =>
		initialQuoteForm(previous, rfq?.quantity),
	);
	const [values, setValues] = React.useState<QuoteFormValues>(initial);
	const [errors, setErrors] = React.useState<readonly QuoteFormError[]>([]);
	const [fields, setFields] = React.useState<Record<string, string>>({});
	const [confirming, setConfirming] = React.useState<QuoteDraft | null>(null);
	const [unconfirmed, setUnconfirmed] = React.useState<SubmitQuoteInput | null>(
		null,
	);
	const [checking, setChecking] = React.useState(false);
	const [basis, setBasis] = React.useState(() => basisOf(detail));
	const [dateInvalid, setDateInvalid] = React.useState(false);
	const today = localIsoDate(new Date());
	const range = rfq?.buyerRequestedRange;
	const budget = budgetCurrency(range);
	const mismatch = budget !== undefined && budget !== currency;
	const locked = mismatch || unconfirmed !== null || submit.isPending;
	const dirty = JSON.stringify(values) !== JSON.stringify(initial);

	React.useEffect(() => {
		if (!dirty) return;
		const warn = (event: BeforeUnloadEvent) => event.preventDefault();
		window.addEventListener("beforeunload", warn);
		return () => window.removeEventListener("beforeunload", warn);
	}, [dirty]);

	const set = <K extends keyof QuoteFormValues>(
		key: K,
		value: QuoteFormValues[K],
	) => setValues((current) => ({ ...current, [key]: value }));

	const goods = parseAmount(values.goods, currency);
	const shipping = parseAmount(values.shipping, currency);
	const quantity = Number(values.quantity);
	const total =
		goods === null || shipping === null
			? null
			: formatMoney(minorToMoney(currency, goods + shipping));
	const price =
		goods !== null && Number.isInteger(quantity) && quantity > 0
			? unitPriceText(minorToMoney(currency, goods), quantity)
			: "";
	const outside =
		goods !== null &&
		Number.isInteger(quantity) &&
		range?.lowerBoundAmount &&
		range.upperBoundAmount &&
		!mismatch
			? outsideBudget(
					goods,
					quantity,
					moneyToMinor(range.lowerBoundAmount),
					moneyToMinor(range.upperBoundAmount),
				)
			: false;

	const adopt = useVersionConflict({
		reload,
		adopt: (latest) => {
			setBasis(basisOf(latest));
			return undefined;
		},
		notify: (message) =>
			onNotice(
				message === VERSION_CONFLICT_RELOAD_FAILED
					? t("reloadFailed")
					: message,
			),
		notice: t("versionConflict"),
	});

	const finish = () => {
		setUnconfirmed(null);
		toast.show({ title: t("sent") });
		onSent();
	};

	const send = async (request: SubmitQuoteInput, resent = false) => {
		onNotice("");
		setFields({});
		onHold();
		try {
			await submit.mutateAsync(request);
		} catch (error) {
			setConfirming(null);
			const unknown = isUnknownOutcome(error);
			if (resent ? !provesNotApplied(error, defaults) : unknown) {
				setUnconfirmed(request);
				if (!unknown) onNotice(errorText(error, defaults));
				return;
			}
			setUnconfirmed(null);
			const failure = submitError(error, defaults);
			if (failure.kind === "conflict") {
				await adopt();
				return;
			}
			if (failure.kind === "fields") {
				setFields(failure.fields);
				onNotice(failure.message ?? "");
				return;
			}
			onNotice(failure.message);
			await reload().catch(() => undefined);
			return;
		}
		setConfirming(null);
		finish();
	};

	const review = (event: React.FormEvent) => {
		event.preventDefault();
		if (locked) return;
		const read = readQuoteForm(values, currency, today);
		if (!read.ok || dateInvalid) {
			setErrors(read.ok ? [] : read.errors);
			return;
		}
		setErrors([]);
		setFields({});
		onNotice("");
		setConfirming(read.draft);
	};

	const confirm = (draft: QuoteDraft) => {
		void send({
			...basis,
			clientRequestId: crypto.randomUUID(),
			quote: quoteOfDraft(draft, currency, previous),
		});
	};

	const checkStatus = async (request: SubmitQuoteInput) => {
		setChecking(true);
		onNotice("");
		try {
			const fresh = await reload();
			if (
				!isNewerVersion(
					fresh.latestResponse,
					request.expectedSellerResponseVersion ?? "",
				)
			) {
				setUnconfirmed(null);
			} else if (matchesSubmitted(fresh.latestResponse, request.quote)) {
				finish();
			} else {
				setUnconfirmed(null);
				setBasis(basisOf(fresh));
				onNotice(t("versionConflict"));
			}
		} catch (error) {
			onNotice(errorText(error, defaults));
		} finally {
			setChecking(false);
		}
	};

	const errorOf = (field: QuoteFormError, ...paths: string[]) =>
		errors.includes(field)
			? t(`errors.${field}`)
			: fieldMessage(fields, ...paths);

	const note = (
		key: "specNote" | "deviation" | "terms",
		path: string,
		label: string,
	) => {
		const message = errorOf(key, path);
		return (
			<Textarea
				label={label}
				value={values[key]}
				onChange={(event) => set(key, event.target.value)}
				disabled={locked}
				description={`${[...values[key]].length}/${NOTE_LIMIT}`}
				errorMessage={message}
				isInvalid={Boolean(message)}
			/>
		);
	};

	const quantityError = errorOf("quantity", "quote.offered_quantity");
	const goodsError = errorOf("goods", "quote.goods_amount");
	const shippingError = errorOf("shipping", "quote.shipping_amount");
	const handlingError = errorOf("handlingDays", "quote.handling_days");
	const promisedError = errorOf("promisedDate", "quote.promised_delivery_date");

	return (
		<form noValidate className="flex flex-col gap-3" onSubmit={review}>
			{mismatch ? (
				<p className="m-0 text-sm text-danger-700" role="alert">
					{t("currencyMismatch")}
				</p>
			) : null}
			<Input
				label={t("quantity")}
				inputMode="numeric"
				value={values.quantity}
				onChange={(event) => set("quantity", event.target.value)}
				disabled={locked}
				endContent={unit}
				description={
					rfq?.quantity !== undefined &&
					values.quantity !== String(rfq.quantity)
						? t("quantityDiffers", { count: rfq.quantity, unit })
						: undefined
				}
				errorMessage={quantityError}
				isInvalid={Boolean(quantityError)}
			/>
			<Input
				label={t("goods")}
				inputMode="decimal"
				value={values.goods}
				onChange={(event) => set("goods", event.target.value)}
				disabled={locked}
				description={price ? t("unitPrice", { price, unit }) : undefined}
				errorMessage={goodsError}
				isInvalid={Boolean(goodsError)}
			/>
			{outside ? (
				<p className="m-0 text-sm text-hk-muted">{t("outsideBudget")}</p>
			) : null}
			<Input
				label={t("shipping")}
				inputMode="decimal"
				value={values.shipping}
				onChange={(event) => set("shipping", event.target.value)}
				disabled={locked}
				errorMessage={shippingError}
				isInvalid={Boolean(shippingError)}
			/>
			<div className="flex justify-between gap-2 border-t pt-2">
				<span>{t("total")}</span>
				<strong data-testid="quote-total">{total ?? "—"}</strong>
			</div>
			<p className="m-0 text-[0.8125rem] text-hk-muted">{t("totalHint")}</p>
			{fieldMessage(fields, "quote.total_amount") ? (
				<p className="m-0 text-sm text-danger-700" role="alert">
					{fieldMessage(fields, "quote.total_amount")}
				</p>
			) : null}
			<Input
				label={t("handlingDays")}
				inputMode="numeric"
				value={values.handlingDays}
				onChange={(event) => set("handlingDays", event.target.value)}
				disabled={locked}
				errorMessage={handlingError}
				isInvalid={Boolean(handlingError)}
			/>
			<DatePicker
				label={t("promisedDate")}
				value={values.promisedDate}
				onChange={(value) => set("promisedDate", value)}
				minDate={today}
				onInvalidChange={setDateInvalid}
				disabled={locked}
				errorMessage={promisedError}
				isInvalid={Boolean(promisedError)}
			/>
			<Select
				label={t("validDays")}
				value={String(values.validDays)}
				onChange={(event) => set("validDays", Number(event.target.value))}
				disabled={locked}
				errorMessage={fieldMessage(fields, "quote.valid_days")}
			>
				{VALID_DAY_CHOICES.map((days) => (
					<option key={days} value={days}>
						{t("days", { count: days })}
					</option>
				))}
			</Select>
			{note("specNote", "quote.spec_note", t("specNote"))}
			{rfq?.exactMatchRequired ? (
				<p className="m-0 text-sm text-hk-muted">{t("exactHint")}</p>
			) : null}
			{note("deviation", "quote.deviation_disclosure", t("deviation"))}
			{note("terms", "quote.terms_note", t("terms"))}

			{unconfirmed ? (
				<div className="flex flex-col gap-2" role="alert">
					<p className="m-0 text-sm text-danger-700">{t("unknownTitle")}</p>
					<div className="flex flex-wrap gap-2">
						<Button
							type="button"
							onClick={() => void send(unconfirmed, true)}
							isLoading={submit.isPending}
							loadingLabel={t("sending")}
							disabled={checking}
						>
							{t("resend")}
						</Button>
						<Button
							type="button"
							variant="bordered"
							color="default"
							onClick={() => void checkStatus(unconfirmed)}
							disabled={checking || submit.isPending}
						>
							{t("checkStatus")}
						</Button>
					</div>
				</div>
			) : (
				<div className="flex justify-end gap-2">
					{onCancel ? (
						<Button
							type="button"
							variant="bordered"
							color="default"
							onClick={onCancel}
							disabled={submit.isPending}
						>
							{t("cancel")}
						</Button>
					) : null}
					<Button type="submit" disabled={locked}>
						{revising ? t("revise") : t("send")}
					</Button>
				</div>
			)}

			{confirming ? (
				<Dialog
					open
					onClose={() => setConfirming(null)}
					title={revising ? t("confirmReviseTitle") : t("confirmSendTitle")}
					closeLabel={t("close")}
					isDismissable={!submit.isPending}
					className="max-sm:max-w-full"
				>
					<div className="flex flex-col gap-2 text-sm">
						<p className="m-0 font-bold">
							{`${itemName} ${confirming.quantity} ${unit}`}
						</p>
						<dl className="m-0 flex flex-col gap-1">
							<QuoteLine label={t("goods")}>
								{formatMoney(minorToMoney(currency, confirming.goods))}
								<span className="block text-hk-muted">
									{t("unitPrice", {
										price: unitPriceText(
											minorToMoney(currency, confirming.goods),
											confirming.quantity,
										),
										unit,
									})}
								</span>
							</QuoteLine>
							<QuoteLine label={t("shipping")}>
								{formatMoney(minorToMoney(currency, confirming.shipping))}
							</QuoteLine>
							<QuoteLine label={t("total")}>
								<strong>
									{formatMoney(minorToMoney(currency, confirming.total))}
								</strong>
							</QuoteLine>
							<QuoteLine label={t("handlingDays")}>
								{confirming.handlingDays}
							</QuoteLine>
							{confirming.promisedDate ? (
								<QuoteLine label={t("promisedDateLabel")}>
									{calendarDateText(dateParts(confirming.promisedDate))}
								</QuoteLine>
							) : null}
							<QuoteLine label={t("validUntil")}>
								{formatTaipeiDateTime(
									estimatedValidUntil(new Date(), confirming.validDays),
								)}
							</QuoteLine>
						</dl>
						<p className="m-0">{t("confirmSendBody")}</p>
						{revising ? <p className="m-0">{t("confirmReviseExtra")}</p> : null}
						<div className="flex justify-end gap-2">
							<Button
								type="button"
								variant="bordered"
								color="default"
								onClick={() => setConfirming(null)}
								disabled={submit.isPending}
							>
								{t("back")}
							</Button>
							<Button
								type="button"
								onClick={() => confirm(confirming)}
								isLoading={submit.isPending}
								loadingLabel={t("sending")}
							>
								{t("confirm")}
							</Button>
						</div>
					</div>
				</Dialog>
			) : null}
		</form>
	);
}
