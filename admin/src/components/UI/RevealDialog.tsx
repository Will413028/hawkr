"use client";

import { type FormEvent, useState } from "react";
import { errorMessage } from "@/lib/error-text";
import Button from "./Button";
import Dialog from "./Dialog";
import "@/styles/pages/DelegatedOperations.css";

export default function RevealDialog({
	idPrefix,
	title,
	reasons,
	onClose,
	onReveal,
}: {
	idPrefix: string;
	title: string;
	reasons: { value: number; label: string }[];
	onClose: () => void;
	onReveal: (reason: number, caseReference: string) => Promise<void>;
}) {
	const [reason, setReason] = useState(0);
	const [caseReference, setCaseReference] = useState("");
	const [error, setError] = useState<string | null>(null);
	const [submitting, setSubmitting] = useState(false);

	const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
		event.preventDefault();
		if (submitting || reason === 0) return;
		setError(null);
		setSubmitting(true);
		try {
			await onReveal(reason, caseReference.trim());
		} catch (caught) {
			setError(errorMessage(caught));
			setSubmitting(false);
		}
	};

	return (
		<Dialog
			variant="operation"
			size="revoke"
			title={title}
			titleIcon="visibility"
			description="理由與案件編號由管理員自行填寫，系統不驗證；本次查看會記入後台紀錄。"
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
					<Button type="submit" loading={submitting} disabled={reason === 0}>
						查看
					</Button>
				</>
			}
		>
			<div className="adm-operation-field">
				<label htmlFor={`${idPrefix}-reason`}>
					理由 <span className="required">*</span>
				</label>
				<select
					id={`${idPrefix}-reason`}
					required
					value={reason}
					onChange={(e) => setReason(Number(e.target.value))}
				>
					<option value={0}>請選擇</option>
					{reasons.map((option) => (
						<option key={option.value} value={option.value}>
							{option.label}
						</option>
					))}
				</select>
			</div>
			<div className="adm-operation-field">
				<label htmlFor={`${idPrefix}-case`}>案件編號（選填）</label>
				<input
					id={`${idPrefix}-case`}
					type="text"
					value={caseReference}
					onChange={(e) => setCaseReference(e.target.value)}
					autoComplete="off"
				/>
				<span className="adm-operation-field-note">
					4–200 個字元，至少包含一個數字。
				</span>
			</div>
			{error && (
				<div className="adm-operation-error" role="alert">
					{error}
				</div>
			)}
		</Dialog>
	);
}
