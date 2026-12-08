"use client";

import type { MaterialSymbolName } from "@hawkr/icons/material-symbol";
import { type FormEvent, type ReactNode, useState } from "react";
import {
	GovernanceNoticeBanner,
	governanceErrorText,
} from "@/app/admin/merchants/[id]/GovernanceNotice";
import { Button, Dialog } from "@/components/UI";
import { MAX_ADMIN_REASON_RUNES } from "@/features/invoices/admin-actions";

export default function InvoiceActionDialog({
	idPrefix,
	title,
	icon,
	description,
	consequence,
	reasonLabel,
	reasonPlaceholder,
	reasonNote,
	maxReasonRunes = MAX_ADMIN_REASON_RUNES,
	confirmText,
	variant = "primary",
	submitLabel,
	submittingLabel,
	extraFields,
	validateExtra,
	failureText,
	onClose,
	onSubmit,
}: {
	idPrefix: string;
	title: string;

	icon: MaterialSymbolName;

	description: string;

	consequence?: string;
	reasonLabel: string;
	reasonPlaceholder?: string;
	reasonNote?: string;
	maxReasonRunes?: number;

	confirmText?: string;
	variant?: "primary" | "danger";
	submitLabel: string;
	submittingLabel: string;

	extraFields?: (disabled: boolean) => ReactNode;

	validateExtra?: () => string | null;

	failureText: string;
	onClose: () => void;

	onSubmit: (reason: string) => Promise<void>;
}) {
	const [reason, setReason] = useState("");
	const [acknowledged, setAcknowledged] = useState(false);
	const [error, setError] = useState<string | null>(null);
	const [submitting, setSubmitting] = useState(false);

	const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
		event.preventDefault();
		if (!reason.trim()) {
			setError("請填寫理由，這一欄會寫入發票稽核紀錄。");
			return;
		}
		if (Array.from(reason.trim()).length > maxReasonRunes) {
			setError(`理由請控制在 ${maxReasonRunes} 字以內。`);
			return;
		}
		if (confirmText && !acknowledged) {
			setError("請先勾選確認，這一步是送出前的最後一道保護。");
			return;
		}
		const extraError = validateExtra?.() ?? null;
		if (extraError) {
			setError(extraError);
			return;
		}
		setError(null);
		setSubmitting(true);
		try {
			await onSubmit(reason.trim());
		} catch (caught) {
			setError(governanceErrorText(caught, failureText));
		} finally {
			setSubmitting(false);
		}
	};

	return (
		<Dialog
			variant="operation"
			title={title}
			titleIcon={icon}
			description={description}
			closeLabel={`關閉${title}視窗`}
			onClose={onClose}
			busy={submitting}
			form={{ onSubmit: handleSubmit }}
			footer={
				<>
					<Button
						variant="ghost"
						type="button"
						onClick={onClose}
						disabled={submitting}
					>
						取消
					</Button>
					<Button
						variant={variant}
						type="submit"
						loading={submitting}
						disabled={confirmText ? !acknowledged : false}
					>
						{submitting ? submittingLabel : submitLabel}
					</Button>
				</>
			}
		>
			{consequence ? (
				<p className="adm-operation-field-note">{consequence}</p>
			) : null}

			{extraFields?.(submitting)}

			<div className="adm-operation-field adm-operation-field--wide">
				<label htmlFor={`${idPrefix}-reason`}>{reasonLabel}</label>
				<textarea
					id={`${idPrefix}-reason`}
					maxLength={maxReasonRunes}
					rows={3}
					required
					value={reason}
					onChange={(event) => {
						setReason(event.target.value);
						setError(null);
					}}
					disabled={submitting}
					placeholder={reasonPlaceholder}
				/>
				<span className="adm-operation-field-note">
					{reasonNote ??
						"理由會寫入發票稽核紀錄（保存 5 年），請寫得讓之後查帳的人看得懂。"}
				</span>
			</div>

			{confirmText ? (
				<div className="adm-operation-field adm-operation-field--wide">
					<label className="invoice-confirm-check" htmlFor={`${idPrefix}-ack`}>
						<input
							id={`${idPrefix}-ack`}
							type="checkbox"
							checked={acknowledged}
							onChange={(event) => {
								setAcknowledged(event.target.checked);
								setError(null);
							}}
							disabled={submitting}
						/>
						<span>{confirmText}</span>
					</label>
				</div>
			) : null}

			<GovernanceNoticeBanner
				notice={error ? { tone: "error", text: error } : null}
			/>
		</Dialog>
	);
}
