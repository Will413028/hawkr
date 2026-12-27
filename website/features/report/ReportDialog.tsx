"use client";

import { fieldMessage } from "@hawkr/api/connect/submit";
import { ReportTargetKind } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { trimGoSpace } from "@hawkr/api/text/server-text";
import { useQueryClient } from "@tanstack/react-query";
import { useTranslations } from "next-intl";
import * as React from "react";
import { Input } from "@/components/ui";
import Button from "@/components/ui/Button";
import { Dialog } from "@/components/ui/Dialog";
import { useAttemptRequestId } from "@/lib/hooks/useAttemptRequestId";
import { useQueryIdentity } from "@/lib/hooks/useQueryIdentity";
import { useDefaultErrorText, useUiText } from "@/lib/i18n/ui-text";
import { queryKeys } from "@/lib/query/keys";
import { submitReport } from "./api";
import {
	CategoryField,
	DescriptionField,
	EvidenceField,
	submitFailureView,
	useEvidenceUploads,
} from "./ReportFormParts";
import {
	DESCRIPTION_MAX,
	ORDER_NO_MAX,
	type ReportFormError,
	reportCategoryOptions,
	validateReportDraft,
} from "./report-logic";

export interface ReportDialogProps {
	open: boolean;
	onClose: () => void;
	storeId: string;

	product?: { id: string; name: string };
}

const RENDERED_FIELDS = new Set([
	"category",
	"description",
	"order_no",
	"evidence_staged_tokens",
]);

type Outcome =
	| { kind: "idle" }
	| { kind: "error"; message: string }
	| { kind: "done"; supplemented: boolean };

export default function ReportDialog({
	open,
	onClose,
	storeId,
	product,
}: ReportDialogProps) {
	const t = useTranslations("report");
	const ut = useUiText();
	const queryClient = useQueryClient();
	const identity = useQueryIdentity();
	const defaults = useDefaultErrorText();
	const targetKind = product
		? ReportTargetKind.PRODUCT
		: ReportTargetKind.STORE;
	const targetId = product ? product.id : storeId;
	const categories = React.useMemo(
		() => reportCategoryOptions(ut, targetKind),
		[ut, targetKind],
	);
	const { requestIdFor, reset: resetRequestId } = useAttemptRequestId();
	const [category, setCategory] = React.useState<string>("");
	const [description, setDescription] = React.useState("");
	const [orderNo, setOrderNo] = React.useState("");
	const evidence = useEvidenceUploads(open);
	const { uploading } = evidence;
	const [busy, setBusy] = React.useState(false);
	const [showErrors, setShowErrors] = React.useState(false);
	const [serverFields, setServerFields] = React.useState<
		Record<string, string>
	>({});
	const [outcome, setOutcome] = React.useState<Outcome>({ kind: "idle" });

	React.useEffect(() => {
		if (!open) return;
		setCategory("");
		setDescription("");
		setOrderNo("");
		setShowErrors(false);
		setServerFields({});
		setOutcome({ kind: "idle" });
		resetRequestId();
	}, [open, resetRequestId]);

	const selected = categories.find((c) => String(c.value) === category);
	const draftErrors = validateReportDraft({
		targetKind,
		category: selected?.value,
		description,
		orderNo,
	});
	const errorText = (e: ReportFormError | undefined) =>
		e === undefined
			? undefined
			: t(
					(
						{
							categoryRequired: "errorCategoryRequired",
							descriptionRequired: "errorDescriptionRequired",
							descriptionTooLong: "errorDescriptionTooLong",
							orderNoTooLong: "errorOrderNoTooLong",
						} as const
					)[e],
					{ max: e === "orderNoTooLong" ? ORDER_NO_MAX : DESCRIPTION_MAX },
				);

	const close = () => {
		if (busy || uploading) return;
		onClose();
	};

	const submit = async () => {
		if (busy) return;
		setShowErrors(true);
		if (Object.keys(draftErrors).length > 0 || !selected || uploading) return;
		setBusy(true);
		setServerFields({});
		setOutcome({ kind: "idle" });
		try {
			const input = {
				target: { kind: targetKind, id: targetId },
				category: selected.value,
				description: trimGoSpace(description),
				orderNo: trimGoSpace(orderNo),
				evidenceStagedTokens: evidence.tokens,
			};
			const response = await submitReport({
				...input,
				requestId: requestIdFor(input),
			});
			void queryClient.invalidateQueries({
				queryKey: queryKeys.buyer.myReports(identity),
			});
			setOutcome({ kind: "done", supplemented: response.supplemented });
		} catch (e) {
			const failure = submitFailureView(e, defaults, RENDERED_FIELDS);
			setServerFields(failure.fields);
			setOutcome({ kind: "error", message: failure.message });
		} finally {
			setBusy(false);
		}
	};

	const clearServerField = (...keys: string[]) =>
		setServerFields((prev) => {
			if (!keys.some((k) => k in prev)) return prev;
			const next = { ...prev };
			for (const k of keys) delete next[k];
			return next;
		});

	const title = product ? t("titleProduct") : t("titleStore");
	const done = outcome.kind === "done";
	const fieldError = (
		key: "category" | "description" | "orderNo",
		...paths: string[]
	) =>
		(showErrors ? errorText(draftErrors[key]) : undefined) ??
		fieldMessage(serverFields, ...paths);

	return (
		<Dialog
			open={open}
			onClose={close}
			size="md"
			title={title}
			footer={
				<div className="flex w-full justify-end gap-2">
					{done ? (
						<Button onClick={onClose}>{t("close")}</Button>
					) : (
						<>
							<Button
								variant="light"
								color="default"
								onClick={close}
								disabled={busy}
							>
								{t("cancel")}
							</Button>
							<Button
								onClick={() => void submit()}
								isLoading={busy}
								loadingLabel={t("submitting")}
								disabled={uploading}
							>
								{t("submit")}
							</Button>
						</>
					)}
				</div>
			}
		>
			{done ? (
				<p className="m-0 text-sm text-hk-heading" role="status">
					{t(outcome.supplemented ? "supplementReceived" : "received")}
				</p>
			) : (
				<div className="grid gap-4">
					{product ? (
						<p className="m-0 text-sm text-hk-muted">
							{t("targetProduct", { name: product.name })}
						</p>
					) : null}
					<CategoryField
						options={categories}
						value={category}
						onChange={(next) => {
							setCategory(next);
							clearServerField("category");
						}}
						disabled={busy}
						error={fieldError("category", "category")}
					/>
					<DescriptionField
						value={description}
						onChange={(next) => {
							setDescription(next);
							clearServerField("description");
						}}
						placeholder={t("descriptionPlaceholder")}
						disabled={busy}
						error={fieldError("description", "description")}
					/>
					<Input
						variant="bordered"
						size="lg"
						label={t("orderNo")}
						value={orderNo}
						onChange={(e) => {
							setOrderNo(e.target.value);
							clearServerField("order_no");
						}}
						disabled={busy}
						isInvalid={fieldError("orderNo", "order_no") !== undefined}
						errorMessage={fieldError("orderNo", "order_no")}
					/>
					<EvidenceField
						evidence={evidence}
						disabled={busy}
						error={fieldMessage(serverFields, "evidence_staged_tokens")}
						onChanged={() => clearServerField("evidence_staged_tokens")}
					/>
					{outcome.kind === "error" && outcome.message ? (
						<p
							className="m-0 text-sm font-semibold text-danger-700"
							role="alert"
						>
							{outcome.message}
						</p>
					) : null}
				</div>
			)}
		</Dialog>
	);
}
