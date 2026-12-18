"use client";

import {
	createConnectQueryKey,
	useMutation as useConnectMutation,
} from "@connectrpc/connect-query";
import { PaymentAdminService } from "@hawkr/api/gen/hawkr/admin/payment/v1alpha1/payment_pb";
import { useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useState } from "react";
import { Button, Dialog, useToast } from "@/components/UI";
import { runAction } from "@/lib/connect-action";
import { GovernanceNoticeBanner } from "../merchants/[id]/GovernanceNotice";
import { NOTE_MAX_RUNES } from "./resolve-anomaly";
import {
	RETRY_INVALID_TEXT,
	RETRY_TEXT,
	retryOrderSettlementRequest,
	validateRetryNote,
} from "./retry-settlement";

export default function RetrySettlementAction({
	paymentOrderId,
	orderNo,
}: {
	paymentOrderId: string;
	orderNo: string;
}) {
	const queryClient = useQueryClient();
	const { showToast } = useToast();
	const mutation = useConnectMutation(
		PaymentAdminService.method.retryOrderSettlement,
	);
	const [open, setOpen] = useState(false);
	const [note, setNote] = useState("");
	const [error, setError] = useState<string | null>(null);
	const [submitting, setSubmitting] = useState(false);

	const close = () => {
		setOpen(false);
		setNote("");
		setError(null);
	};

	const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
		event.preventDefault();
		if (submitting) return;
		const invalid = validateRetryNote(note);
		if (invalid) {
			setError(RETRY_INVALID_TEXT[invalid]);
			return;
		}
		setError(null);
		setSubmitting(true);
		const result = await runAction(
			() =>
				mutation.mutateAsync(retryOrderSettlementRequest(paymentOrderId, note)),
			{ fallback: RETRY_TEXT.failed, conflictText: RETRY_TEXT.failed },
		);
		setSubmitting(false);
		if (!result.ok) {
			setError(result.text);
			return;
		}
		close();
		showToast(RETRY_TEXT.success, "success");
		void queryClient.invalidateQueries({
			queryKey: createConnectQueryKey({
				schema: PaymentAdminService.method.listBlockedSettlements,
				cardinality: undefined,
			}),
		});
	};

	return (
		<>
			<Button variant="outline" size="sm" onClick={() => setOpen(true)}>
				{RETRY_TEXT.button}
			</Button>
			{open && (
				<Dialog
					variant="operation"
					size="revoke"
					title={RETRY_TEXT.title}
					titleIcon="paid"
					description={RETRY_TEXT.description}
					closeLabel="關閉重新嘗試視窗"
					onClose={close}
					busy={submitting}
					form={{ onSubmit: handleSubmit }}
					footer={
						<>
							<Button
								variant="ghost"
								type="button"
								onClick={close}
								disabled={submitting}
							>
								{RETRY_TEXT.cancel}
							</Button>
							<Button type="submit" loading={submitting}>
								{RETRY_TEXT.confirm}
							</Button>
						</>
					}
				>
					<div className="adm-audit-revoke-target">
						<span>訂單 · {orderNo}</span>
					</div>
					<label
						className="form-label"
						htmlFor="retry-settlement-note"
						style={{ marginTop: 16 }}
					>
						{RETRY_TEXT.noteLabel} <span className="required">*</span>
					</label>
					<textarea
						id="retry-settlement-note"
						className="form-textarea"
						rows={3}
						value={note}
						disabled={submitting}
						onChange={(e) => {
							setNote(e.target.value);
							setError(null);
						}}
					/>
					<p className="adm-operation-field-note">
						寫進後台動作紀錄；最多 {NOTE_MAX_RUNES} 字。
					</p>
					<GovernanceNoticeBanner
						notice={error ? { tone: "error", text: error } : null}
					/>
				</Dialog>
			)}
		</>
	);
}
