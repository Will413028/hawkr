"use client";

import * as React from "react";
import { Select, Textarea } from "@/components/ui";
import Button from "@/components/ui/Button";
import { Dialog } from "@/components/ui/Dialog";
import { INVOICE_COMPLAINT_TEXT } from "@/features/invoices/i18n";

const T = INVOICE_COMPLAINT_TEXT;

const DESCRIPTION_MAX = 500;

export interface ComplaintReasonOption {
	value: string;
	label: string;
}

interface InvoiceComplaintDialogProps {
	open: boolean;
	orderNo: string;

	sellerName: string;

	expectedDocLabel: string;

	reasonOptions: ComplaintReasonOption[];
	submitting: boolean;

	errorMessage: string;
	onClose: () => void;
	onSubmit: (reasonCode: string, description: string) => void;
}

export function InvoiceComplaintDialog({
	open,
	orderNo,
	sellerName,
	expectedDocLabel,
	reasonOptions,
	submitting,
	errorMessage,
	onClose,
	onSubmit,
}: InvoiceComplaintDialogProps) {
	const firstReason = reasonOptions[0]?.value ?? "";
	const [reasonCode, setReasonCode] = React.useState(firstReason);
	const [text, setText] = React.useState("");
	const countId = React.useId();

	React.useEffect(() => {
		if (open) {
			setReasonCode(firstReason);
			setText("");
		}
	}, [open, firstReason]);

	return (
		<Dialog
			open={open}
			onClose={onClose}
			title={T.createTitle}
			description={T.createDescription}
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
						loadingLabel={T.submitting}
						disabled={text.length > DESCRIPTION_MAX}
						onClick={() => onSubmit(reasonCode, text.trim())}
					>
						{T.submitCta}
					</Button>
				</>
			}
		>
			<dl className="m-0 grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1.5 rounded-hkui-lg bg-content2 p-4 text-sm">
				<dt className="m-0 text-hk-muted">{T.fieldOrderNo}</dt>
				<dd className="m-0 tabular-nums text-hk-body">{orderNo}</dd>
				{sellerName ? (
					<>
						<dt className="m-0 text-hk-muted">{T.fieldSeller}</dt>
						<dd className="m-0 text-hk-body">{sellerName}</dd>
					</>
				) : null}
				{expectedDocLabel ? (
					<>
						<dt className="m-0 text-hk-muted">{T.fieldExpectedDoc}</dt>
						<dd className="m-0 text-hk-body">{expectedDocLabel}</dd>
					</>
				) : null}
			</dl>

			{reasonOptions.length > 1 ? (
				<div className="mt-3">
					<Select
						label={T.fieldReason}
						size="lg"
						value={reasonCode}
						onChange={(e) => setReasonCode(e.target.value)}
					>
						{reasonOptions.map((option) => (
							<option key={option.value} value={option.value}>
								{option.label}
							</option>
						))}
					</Select>
				</div>
			) : (
				<dl className="m-0 mt-3 grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 text-sm">
					<dt className="m-0 text-hk-muted">{T.fieldReason}</dt>
					<dd className="m-0 text-hk-body">
						{reasonOptions[0]?.label ?? T.reasonNotReceived}
					</dd>
				</dl>
			)}

			<div className="mt-3">
				<Textarea
					label={T.descriptionLabel}
					variant="bordered"
					size="lg"
					value={text}
					onChange={(e) => setText(e.target.value.slice(0, DESCRIPTION_MAX))}
					placeholder={T.descriptionPlaceholder}
					minRows={4}
					maxLength={DESCRIPTION_MAX}
					aria-describedby={countId}
					disabled={submitting}
				/>
				<span
					id={countId}
					className="mt-1 block text-right text-xs tabular-nums text-hk-muted"
				>
					{text.length} / {DESCRIPTION_MAX}
				</span>
			</div>

			<p className="m-0 mt-3 text-xs text-info-700">{T.slaHint}</p>
			<p className="m-0 mt-1 text-xs text-hk-muted">{T.retryKeepsRequest}</p>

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

export default InvoiceComplaintDialog;
