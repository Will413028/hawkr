"use client";

import { Code, ConnectError } from "@connectrpc/connect";
import { errorText } from "@hawkr/api/connect/errors";
import { fieldMessage } from "@hawkr/api/connect/submit";
import type { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import type { ReportTargetKind } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { trimGoSpace } from "@hawkr/api/text/server-text";
import { useTranslations } from "next-intl";
import * as React from "react";
import Button from "@/components/ui/Button";
import { Dialog } from "@/components/ui/Dialog";
import { useAttemptRequestId } from "@/lib/hooks/useAttemptRequestId";
import { useDefaultErrorText, useUiText } from "@/lib/i18n/ui-text";
import { addReportSupplement } from "./api";
import type { MyReportDetail } from "./hooks";
import {
	CategoryField,
	DescriptionField,
	EvidenceField,
	submitFailureView,
	useEvidenceUploads,
} from "./ReportFormParts";
import {
	DESCRIPTION_MAX,
	reportCategoryOptions,
	type SupplementFormError,
	validateSupplementDescription,
} from "./report-logic";

export interface SupplementDialogProps {
	open: boolean;
	onClose: () => void;
	reportId: string;
	targetKind: ReportTargetKind;
	defaultCategory: PolicyCategory;

	onAdded: (latest: MyReportDetail) => void;

	onStale: (message: string) => void;
}

const RENDERED_FIELDS = new Set([
	"category",
	"description",
	"evidence_staged_tokens",
]);

type Outcome =
	| { kind: "idle" }
	| { kind: "error"; message: string }
	| { kind: "done" };

export default function SupplementDialog({
	open,
	onClose,
	reportId,
	targetKind,
	defaultCategory,
	onAdded,
	onStale,
}: SupplementDialogProps) {
	const t = useTranslations("report");
	const defaults = useDefaultErrorText();
	const ut = useUiText();
	const evidence = useEvidenceUploads(open);
	const categories = React.useMemo(
		() => reportCategoryOptions(ut, targetKind),
		[ut, targetKind],
	);
	const { requestIdFor, reset: resetRequestId } = useAttemptRequestId();
	const [category, setCategory] = React.useState("");
	const [description, setDescription] = React.useState("");
	const [busy, setBusy] = React.useState(false);
	const [showErrors, setShowErrors] = React.useState(false);
	const [outcome, setOutcome] = React.useState<Outcome>({ kind: "idle" });
	const [serverFields, setServerFields] = React.useState<
		Record<string, string>
	>({});

	React.useEffect(() => {
		if (!open) return;
		setCategory(String(defaultCategory));
		setDescription("");
		setShowErrors(false);
		setOutcome({ kind: "idle" });
		setServerFields({});
		resetRequestId();
	}, [open, defaultCategory, resetRequestId]);

	const draftError: SupplementFormError | undefined =
		validateSupplementDescription(description);
	const localError = showErrors
		? draftError === "descriptionRequired"
			? t("errorDescriptionRequired")
			: draftError === "descriptionTooLong"
				? t("errorDescriptionTooLong", { max: DESCRIPTION_MAX })
				: undefined
		: undefined;
	const fieldError = localError ?? fieldMessage(serverFields, "description");

	const selected = categories.find((c) => String(c.value) === category);
	const categoryError =
		showErrors && !selected
			? t("errorCategoryRequired")
			: fieldMessage(serverFields, "category");
	const clearServerField = (key: string) =>
		setServerFields((prev) => {
			if (!(key in prev)) return prev;
			const next = { ...prev };
			delete next[key];
			return next;
		});

	const close = () => {
		if (busy || evidence.uploading) return;
		onClose();
	};

	const submit = async () => {
		if (busy) return;
		setShowErrors(true);
		if (draftError !== undefined || evidence.uploading) return;
		if (!selected) return;
		setBusy(true);
		setServerFields({});
		setOutcome({ kind: "idle" });
		try {
			const input = {
				reportId,
				category: selected.value,
				description: trimGoSpace(description),
				evidenceStagedTokens: evidence.tokens,
			};
			const response = await addReportSupplement({
				...input,
				requestId: requestIdFor(input),
			});
			onAdded(response);
			setOutcome({ kind: "done" });
		} catch (e) {
			const failure = submitFailureView(e, defaults, RENDERED_FIELDS);
			if (
				ConnectError.from(e).code === Code.FailedPrecondition &&
				Object.keys(failure.fields).length === 0
			) {
				onStale(errorText(e, defaults));
				onClose();
				return;
			}
			setServerFields(failure.fields);
			setOutcome({ kind: "error", message: failure.message });
		} finally {
			setBusy(false);
		}
	};

	const done = outcome.kind === "done";
	return (
		<Dialog
			open={open}
			onClose={close}
			size="md"
			title={t("supplementTitle")}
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
								disabled={evidence.uploading}
							>
								{t("supplementSubmit")}
							</Button>
						</>
					)}
				</div>
			}
		>
			{done ? (
				<p className="m-0 text-sm text-hk-heading" role="status">
					{t("supplementReceived")}
				</p>
			) : (
				<div className="grid gap-4">
					<CategoryField
						options={categories}
						value={category}
						onChange={(next) => {
							setCategory(next);
							clearServerField("category");
						}}
						disabled={busy}
						error={categoryError}
					/>
					<DescriptionField
						value={description}
						onChange={(next) => {
							setDescription(next);
							clearServerField("description");
						}}
						placeholder={t("supplementPlaceholder")}
						disabled={busy}
						error={fieldError}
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
