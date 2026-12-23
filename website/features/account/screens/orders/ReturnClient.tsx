"use client";

import { Code, ConnectError } from "@connectrpc/connect";
import { fieldMessage } from "@hawkr/api/connect/submit";
import {
	type BuyerOrder,
	ReturnReason,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { goTrimmedRuneCount } from "@hawkr/api/text/server-text";
import {
	orderingAfterSaleAlreadyOpen,
	orderingAfterSaleNotAllowed,
	orderingAfterSaleWindowClosed,
	orderingReturnReason,
	orderingReturnReasonBuyerRequestNotice,
	orderingReturnRequestRequestNote,
} from "@hawkr/ui-text/keys";
import {
	ORDERING_REPORT_NOT_RECEIVED_REQUEST_DESCRIPTION_MAX_RUNES as NOT_RECEIVED_DESCRIPTION_MAX,
	ORDERING_CREATE_RETURN_REQUEST_REQUEST_DESCRIPTION_MAX_RUNES as RETURN_DESCRIPTION_MAX,
} from "@hawkr/ui-text/limits";
import { useTranslations } from "next-intl";
import * as React from "react";
import EmptyStatePanel from "@/components/shared/EmptyStatePanel";
import Link from "@/components/shared/Link";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import { Dropdown, Textarea } from "@/components/ui";
import Button from "@/components/ui/Button";
import {
	AfterSalePhotoUploader,
	type StagedPhoto,
} from "@/features/after-sales/components/AfterSalePhotoUploader";
import AfterSaleSubmitError from "@/features/after-sales/components/AfterSaleSubmitError";
import { uploadAfterSaleEvidence } from "@/features/after-sales/evidenceUpload";
import { actionErrorText } from "@/lib/connect/error-text";
import {
	useCreateReturnRequest,
	useRefreshBuyerAfterSales,
	useReportNotReceived,
} from "@/lib/hooks/useAfterSales";
import { useBuyerOrder } from "@/lib/hooks/useBuyerOrders";
import {
	optionalText,
	useDefaultErrorText,
	useUiText,
} from "@/lib/i18n/ui-text";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";
import {
	AFTER_SALE_PHOTO_LIMIT,
	notReceivedEligibility,
	openAfterSale,
	returnEligibility,
} from "@/lib/orders/after-sale";
import { afterSaleFailure } from "@/lib/orders/after-sale-error";
import { emptyAttempt, requestIdFor } from "@/lib/orders/request-id";

const REASONS: readonly ReturnReason[] = [
	ReturnReason.DEFECTIVE,
	ReturnReason.WRONG_ITEM,
	ReturnReason.NOT_AS_DESCRIBED,
	ReturnReason.CHANGE_OF_MIND,
	ReturnReason.OTHER,
];

type Mode = "notReceived" | "return";

export default function ReturnClient({ orderNo }: { orderNo: string }) {
	const t = useTranslations("afterSales");
	const defaults = useDefaultErrorText();
	const { order, loading, error, retry } = useBuyerOrder(orderNo);

	if (order) {
		return (
			<Shell orderNo={order.orderNo}>
				<Application order={order} />
			</Shell>
		);
	}
	const notFound =
		error instanceof ConnectError && error.code === Code.NotFound;
	return (
		<Shell orderNo={orderNo}>
			{loading ? (
				<p>{t("loading")}</p>
			) : notFound || !error ? (
				<p role="alert">{t("orderNotFound")}</p>
			) : (
				<div className="flex flex-wrap items-center gap-3" role="alert">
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
			)}
		</Shell>
	);
}

function Shell({
	orderNo,
	children,
}: {
	orderNo: string;
	children: React.ReactNode;
}) {
	const t = useTranslations("afterSales");
	return (
		<div className="returns-page">
			<SellerPageShell
				title={t("applyTitle")}
				subtitle={orderNo}
				actions={
					<Button
						href={`/account/orders/${orderNo}`}
						variant="bordered"
						color="default"
						size="sm"
					>
						{t("backToOrder")}
					</Button>
				}
			>
				{children}
			</SellerPageShell>
		</div>
	);
}

function Unavailable({ order }: { order: BuyerOrder }) {
	const t = useTranslations("afterSales");
	const ut = useUiText();
	const open = openAfterSale(order.afterSales);
	const states = [returnEligibility(order), notReceivedEligibility(order)];
	const text = open
		? ut(orderingAfterSaleAlreadyOpen())
		: states.includes("closed")
			? ut(orderingAfterSaleWindowClosed())
			: ut(orderingAfterSaleNotAllowed());
	return (
		<div className="flex flex-col items-center gap-3">
			<EmptyStatePanel icon="paper" title={text} description="" />
			{open ? (
				<Link href={`/account/after-sales/${open.id}`}>{t("view")}</Link>
			) : null}
		</div>
	);
}

function Application({ order }: { order: BuyerOrder }) {
	const t = useTranslations("afterSales");
	const ut = useUiText();
	const router = useObservedRouter("order_return");
	const create = useCreateReturnRequest();
	const report = useReportNotReceived();
	const refresh = useRefreshBuyerAfterSales();
	const attempt = React.useRef(emptyAttempt());
	const canReturn = returnEligibility(order) === "ok";
	const canReport = notReceivedEligibility(order) === "ok";
	const [chosen, setMode] = React.useState<Mode | null>(null);
	const mode: Mode = chosen ?? (canReturn ? "return" : "notReceived");
	const [reason, setReason] = React.useState<ReturnReason>(
		ReturnReason.UNSPECIFIED,
	);
	const [description, setDescription] = React.useState("");
	const [photos, setPhotos] = React.useState<StagedPhoto[]>([]);
	const [uploading, setUploading] = React.useState(false);
	const [reasonError, setReasonError] = React.useState("");
	const [descriptionError, setDescriptionError] = React.useState("");

	const write = mode === "return" ? create : report;
	const busy =
		create.isPending ||
		report.isPending ||
		create.isSuccess ||
		report.isSuccess;

	if (!canReturn && !canReport && !busy && !write.error) {
		return <Unavailable order={order} />;
	}

	const descriptionMax =
		mode === "return" ? RETURN_DESCRIPTION_MAX : NOT_RECEIVED_DESCRIPTION_MAX;

	const submit = async (event: React.FormEvent) => {
		event.preventDefault();
		if (busy || uploading) return;
		if (goTrimmedRuneCount(description) > descriptionMax) {
			setDescriptionError(t("descriptionTooLong", { max: descriptionMax }));
			return;
		}
		if (mode === "return" && reason === ReturnReason.UNSPECIFIED) {
			setReasonError(t("reasonRequired"));
			return;
		}
		try {
			let id: string | undefined;
			if (mode === "return") {
				const input = {
					orderNo: order.orderNo,
					reason,
					description,
					evidenceStagedTokens: photos.map((photo) => photo.token),
				};
				const res = await create.mutateAsync({
					...input,
					requestId: requestIdFor(attempt.current, { mode, ...input }),
				});
				id = res.afterSale?.id;
			} else {
				const input = { orderNo: order.orderNo, description };
				const res = await report.mutateAsync({
					...input,
					requestId: requestIdFor(attempt.current, { mode, ...input }),
				});
				id = res.afterSale?.id;
			}
			router.push(id ? `/account/after-sales/${id}` : "/account/after-sales");
		} catch {}
	};

	const option = (value: Mode, label: string, enabled: boolean) => (
		<label className="flex items-center gap-3 p-[14px_16px] bg-content2 border border-divider rounded-hkui-lg cursor-pointer has-[:checked]:border-hkui-primary has-[:disabled]:opacity-50">
			<input
				type="radio"
				name="after-sale-type"
				checked={mode === value}
				disabled={!enabled || busy}
				className="w-[18px] h-[18px] accent-hkui-primary"
				onChange={() => {
					setMode(value);
					create.reset();
					report.reset();
				}}
			/>
			<span className="text-sm font-bold">{label}</span>
		</label>
	);

	const fields = fieldsOf(write.error);

	return (
		<form
			noValidate
			className="flex flex-col gap-4"
			onSubmit={(event) => void submit(event)}
		>
			<fieldset className="m-0 flex flex-col gap-2 rounded-hkui-lg border border-divider bg-content1 p-[18px]">
				<legend className="px-1 text-base font-bold">
					{t("whatHappened")}
				</legend>
				{option("notReceived", t("optionNotReceived"), canReport)}
				{option("return", t("optionReturn"), canReturn)}
			</fieldset>
			<section className="flex flex-col gap-3 rounded-hkui-lg border border-divider bg-content1 p-[18px]">
				{mode === "return" ? (
					<Dropdown
						label={t("reason")}
						placeholder={t("reasonPlaceholder")}
						value={
							reason === ReturnReason.UNSPECIFIED ? undefined : String(reason)
						}
						onChange={(value) => {
							setReason(Number(value) as ReturnReason);
							setReasonError("");
						}}
						items={REASONS.map((value) => {
							const message = orderingReturnReason(value);
							return {
								value: String(value),
								label: message ? ut(message) : "",
							};
						})}
						errorMessage={reasonError || fieldMessage(fields, "reason")}
						isInvalid={Boolean(reasonError)}
					/>
				) : null}
				<Textarea
					label={t("description")}
					value={description}
					onChange={(event) => {
						setDescription(event.target.value);
						setDescriptionError("");
					}}
					description={`${goTrimmedRuneCount(description)}/${descriptionMax}`}
					errorMessage={descriptionError || fieldMessage(fields, "description")}
					isInvalid={Boolean(
						descriptionError || fieldMessage(fields, "description"),
					)}
				/>
				{mode === "return" ? (
					<AfterSalePhotoUploader
						label={t("photos")}
						value={photos}
						onChange={setPhotos}
						max={AFTER_SALE_PHOTO_LIMIT}
						upload={uploadAfterSaleEvidence}
						onUploadingChange={setUploading}
						disabled={busy}
						error={fieldMessage(fields, "evidence_staged_tokens")}
					/>
				) : null}
			</section>
			{mode === "return" ? (
				<p className="m-0 text-sm text-hk-muted">
					{ut(orderingReturnRequestRequestNote())}{" "}
					{optionalText(ut, orderingReturnReasonBuyerRequestNotice(reason))}
				</p>
			) : null}
			<AfterSaleSubmitError
				error={write.error}
				onRefresh={() => {
					write.reset();
					void refresh();
				}}
				viewHref={`/account/orders/${order.orderNo}`}
				shownFields={["reason", "description", "evidence_staged_tokens"]}
			/>
			<div className="flex flex-wrap justify-end gap-2">
				<Button
					href={`/account/orders/${order.orderNo}`}
					variant="bordered"
					color="default"
				>
					{t("back")}
				</Button>
				<Button
					type="submit"
					disabled={busy || uploading}
					isLoading={create.isPending || report.isPending}
					loadingLabel={t("submitting")}
				>
					{t("submit")}
				</Button>
			</div>
		</form>
	);
}

function fieldsOf(error: unknown): Record<string, string> {
	const failure = error ? afterSaleFailure(error) : null;
	return failure?.kind === "fields" ? failure.fields : {};
}
