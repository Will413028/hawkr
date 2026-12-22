"use client";

import { createClient } from "@connectrpc/connect";
import { useTransport } from "@connectrpc/connect-query";
import {
	OrderingAdminService,
	RecipientRevealReason,
	type RevealRecipientContactResponse,
} from "@hawkr/api/gen/hawkr/admin/ordering/v1alpha1/ordering_pb";
import { adminOrderingRecipientRevealReason } from "@hawkr/ui-text/keys";
import { type FormEvent, useState } from "react";
import { Button, Dialog } from "@/components/UI";
import { errorMessage } from "@/lib/error-text";
import { staffTextOrUnknown } from "@/lib/ui-text";
import "@/styles/pages/DelegatedOperations.css";

const REASONS = [
	RecipientRevealReason.BUYER_COMPLAINT,
	RecipientRevealReason.DELIVERY_DISPUTE,
	RecipientRevealReason.LEGAL_REQUEST,
	RecipientRevealReason.RISK_INVESTIGATION,
];

export default function RevealRecipientDialog({
	orderNo,
	onClose,
	onRevealed,
}: {
	orderNo: string;
	onClose: () => void;
	onRevealed: (revealed: RevealRecipientContactResponse) => void;
}) {
	const transport = useTransport();
	const [reason, setReason] = useState(RecipientRevealReason.UNSPECIFIED);
	const [caseReference, setCaseReference] = useState("");
	const [error, setError] = useState<string | null>(null);
	const [submitting, setSubmitting] = useState(false);

	const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
		event.preventDefault();
		if (submitting || reason === RecipientRevealReason.UNSPECIFIED) return;
		setError(null);
		setSubmitting(true);
		try {
			const revealed = await createClient(
				OrderingAdminService,
				transport,
			).revealRecipientContact({
				orderNo,
				reason,
				caseReference: caseReference.trim(),
			});
			onRevealed(revealed);
		} catch (caught) {
			setError(errorMessage(caught));
			setSubmitting(false);
		}
	};

	return (
		<Dialog
			variant="operation"
			size="revoke"
			title="查看完整收件資料"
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
					<Button
						type="submit"
						loading={submitting}
						disabled={reason === RecipientRevealReason.UNSPECIFIED}
					>
						查看
					</Button>
				</>
			}
		>
			<div className="adm-operation-field">
				<label htmlFor="order-reveal-reason">
					理由 <span className="required">*</span>
				</label>
				<select
					id="order-reveal-reason"
					required
					value={reason}
					onChange={(e) => setReason(Number(e.target.value))}
				>
					<option value={RecipientRevealReason.UNSPECIFIED}>請選擇</option>
					{REASONS.map((value) => (
						<option key={value} value={value}>
							{staffTextOrUnknown(adminOrderingRecipientRevealReason(value))}
						</option>
					))}
				</select>
			</div>
			<div className="adm-operation-field">
				<label htmlFor="order-reveal-case">案件編號（選填）</label>
				<input
					id="order-reveal-case"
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
