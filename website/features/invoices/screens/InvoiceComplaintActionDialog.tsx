"use client";

import * as React from "react";
import { Textarea } from "@/components/ui";
import Button from "@/components/ui/Button";
import { Dialog } from "@/components/ui/Dialog";
import { INVOICE_COMPLAINT_TEXT } from "@/features/invoices/i18n";
import { complaintActionFieldRule } from "@/lib/invoices/complaintStatus";

const T = INVOICE_COMPLAINT_TEXT;

const REASON_MAX = 500;

export type ComplaintActionKind = "reject" | "withdraw" | "reopen";

interface InvoiceComplaintActionDialogProps {
	kind: ComplaintActionKind | null;

	reopenRemaining: number;
	submitting: boolean;
	errorMessage: string;
	onClose: () => void;

	onConfirm: (reason: string) => void;
}

export function InvoiceComplaintActionDialog({
	kind,
	reopenRemaining,
	submitting,
	errorMessage,
	onClose,
	onConfirm,
}: InvoiceComplaintActionDialogProps) {
	const [text, setText] = React.useState("");
	const countId = React.useId();

	React.useEffect(() => {
		if (kind) setText("");
	}, [kind]);

	const rule = complaintActionFieldRule(kind ?? "withdraw");
	const needsReason = rule.required;
	const hasField = rule.hasField;
	const blocked =
		(needsReason && text.trim().length === 0) || text.length > REASON_MAX;

	const title =
		kind === "reject"
			? T.rejectTitle
			: kind === "withdraw"
				? T.withdrawTitle
				: T.reopenTitle;
	const description =
		kind === "reject"
			? T.rejectDescription
			: kind === "withdraw"
				? T.withdrawDescription
				: T.reopenDescription(reopenRemaining);
	const confirmLabel =
		kind === "reject"
			? T.rejectCta
			: kind === "withdraw"
				? T.withdrawConfirm
				: T.reopenConfirm;

	return (
		<Dialog
			open={kind !== null}
			onClose={onClose}
			title={title}
			description={description}
			size="md"
			isDismissable={!submitting}
			showCloseButton={!submitting}
			footer={
				<>
					<Button
						variant="bordered"
						color="default"
						size="lg"
						disabled={submitting}
						onClick={onClose}
					>
						{T.cancel}
					</Button>
					<Button
						color="warning"
						size="lg"
						isLoading={submitting}
						loadingLabel="處理中"
						disabled={blocked}
						onClick={() => onConfirm(text.trim())}
					>
						{confirmLabel}
					</Button>
				</>
			}
		>
			{hasField ? (
				<div>
					<Textarea
						label={kind === "reject" ? T.rejectFieldLabel : T.reopenFieldLabel}
						variant="bordered"
						size="lg"
						isRequired={needsReason}
						value={text}
						onChange={(e) => setText(e.target.value.slice(0, REASON_MAX))}
						minRows={4}
						maxLength={REASON_MAX}
						aria-describedby={countId}
						disabled={submitting}
					/>
					<span
						id={countId}
						className="mt-1 block text-right text-xs tabular-nums text-hk-muted"
					>
						{text.length} / {REASON_MAX}
					</span>
				</div>
			) : null}

			<p className="m-0 mt-3 text-xs text-hk-muted">{T.retryKeepsRequest}</p>

			{errorMessage ? (
				<p
					className="m-0 mt-3 text-sm font-semibold text-danger-700"
					role="alert"
				>
					{errorMessage}
				</p>
			) : null}
		</Dialog>
	);
}

export default InvoiceComplaintActionDialog;
