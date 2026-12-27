"use client";

import { Code, ConnectError } from "@connectrpc/connect";
import { errorText } from "@hawkr/api/connect/errors";
import { fieldMessage, submitError } from "@hawkr/api/connect/submit";
import type { Enforcement } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { goTrimmedRuneCount, trimGoSpace } from "@hawkr/api/text/server-text";
import { useTranslations } from "next-intl";
import * as React from "react";
import { Textarea } from "@/components/ui";
import Button from "@/components/ui/Button";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { submitEnforcementAppeal } from "./api";

export const APPEAL_REASON_MAX = 2000;

export default function AppealForm({
	enforcementId,
	onSubmitted,
	onStale,
}: {
	enforcementId: string;
	onSubmitted: (latest: Enforcement) => void;
	onStale: (message: string) => void;
}) {
	const t = useTranslations("account.enforcements");
	const defaults = useDefaultErrorText();
	const countId = React.useId();
	const [reason, setReason] = React.useState("");
	const [busy, setBusy] = React.useState(false);
	const [showErrors, setShowErrors] = React.useState(false);
	const [fieldError, setFieldError] = React.useState<string>();
	const [message, setMessage] = React.useState<string>();
	const attempt = React.useRef({ reason: "", requestId: "" });

	const length = goTrimmedRuneCount(reason);
	const draftError =
		length === 0
			? t("appealRequired")
			: length > APPEAL_REASON_MAX
				? t("appealTooLong", { max: APPEAL_REASON_MAX })
				: undefined;
	const shownError = (showErrors ? draftError : undefined) ?? fieldError;

	const submit = async (event: React.FormEvent) => {
		event.preventDefault();
		if (busy) return;
		setShowErrors(true);
		if (draftError !== undefined) return;
		const sent = trimGoSpace(reason);
		if (attempt.current.reason !== sent) {
			attempt.current = { reason: sent, requestId: crypto.randomUUID() };
		}
		setBusy(true);
		setFieldError(undefined);
		setMessage(undefined);
		try {
			const response = await submitEnforcementAppeal({
				enforcementId,
				reason: sent,
				requestId: attempt.current.requestId,
			});
			if (response.enforcement) onSubmitted(response.enforcement);
		} catch (e) {
			if (ConnectError.from(e).code === Code.FailedPrecondition) {
				onStale(errorText(e, defaults));
				return;
			}
			const failure = submitError(e, defaults);
			if (failure.kind === "fields") {
				const onReason = fieldMessage(failure.fields, "reason");
				setFieldError(onReason);
				setMessage(onReason ? failure.message : defaults(Code.InvalidArgument));
			} else {
				setMessage(
					failure.kind === "message"
						? failure.message
						: defaults(Code.Internal),
				);
			}
		} finally {
			setBusy(false);
		}
	};

	return (
		<form className="flex flex-col gap-2" onSubmit={submit} noValidate>
			<div className="grid gap-1">
				<Textarea
					label={t("appealReason")}
					variant="bordered"
					size="lg"
					isRequired
					value={reason}
					onChange={(e) => {
						setReason(e.target.value);
						setFieldError(undefined);
					}}
					placeholder={t("appealPlaceholder")}
					minRows={4}
					aria-describedby={countId}
					disabled={busy}
					isInvalid={shownError !== undefined}
					errorMessage={shownError}
				/>
				<span
					id={countId}
					className="text-right text-xs text-hk-muted tabular-nums"
				>
					{length}/{APPEAL_REASON_MAX}
				</span>
			</div>
			{message ? (
				<p className="m-0 text-sm font-semibold text-danger-700" role="alert">
					{message}
				</p>
			) : null}
			<Button
				type="submit"
				isLoading={busy}
				loadingLabel={t("appealSubmitting")}
			>
				{t("appealSubmit")}
			</Button>
		</form>
	);
}
