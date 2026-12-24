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
import {
	DUPLICATE_CHOICES,
	DUPLICATE_TEXT,
	type DuplicateChoice,
	duplicateProblem,
	duplicateRequest,
} from "./handle-refund";

export default function DuplicateRefundAction({
	duplicateId,
	orderNo,
}: {
	duplicateId: string;
	orderNo: string;
}) {
	const [open, setOpen] = useState(false);
	return (
		<>
			<Button variant="outline" size="sm" onClick={() => setOpen(true)}>
				{DUPLICATE_TEXT.button}
			</Button>
			{open && (
				<DuplicateRefundDialog
					duplicateId={duplicateId}
					orderNo={orderNo}
					onClose={() => setOpen(false)}
				/>
			)}
		</>
	);
}

function DuplicateRefundDialog({
	duplicateId,
	orderNo,
	onClose,
}: {
	duplicateId: string;
	orderNo: string;
	onClose: () => void;
}) {
	const queryClient = useQueryClient();
	const { showToast } = useToast();
	const mutation = useConnectMutation(
		PaymentAdminService.method.resolvePaymentRefundDuplicate,
	);
	const [choice, setChoice] = useState<DuplicateChoice | "">("");
	const [note, setNote] = useState("");
	const [error, setError] = useState<string | null>(null);
	const [submitting, setSubmitting] = useState(false);

	const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
		event.preventDefault();
		if (submitting) return;
		const problem = duplicateProblem(choice, note);
		if (problem || choice === "") {
			setError(problem);
			return;
		}
		setError(null);
		setSubmitting(true);
		const result = await runAction(
			() => mutation.mutateAsync(duplicateRequest(duplicateId, choice, note)),
			{ fallback: DUPLICATE_TEXT.failed, conflictText: DUPLICATE_TEXT.failed },
		);
		setSubmitting(false);
		if (!result.ok) {
			setError(result.text);
			return;
		}
		onClose();
		showToast(DUPLICATE_TEXT.success, "success");
		void queryClient.invalidateQueries({
			queryKey: createConnectQueryKey({
				schema: PaymentAdminService.method.listPaymentRefundDuplicates,
				cardinality: undefined,
			}),
		});
	};

	return (
		<Dialog
			variant="operation"
			size="revoke"
			title={DUPLICATE_TEXT.title}
			titleIcon="paid"
			closeLabel="關閉處理重複退款視窗"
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
						{DUPLICATE_TEXT.cancel}
					</Button>
					<Button type="submit" loading={submitting}>
						{submitting ? DUPLICATE_TEXT.submitting : DUPLICATE_TEXT.confirm}
					</Button>
				</>
			}
		>
			<div className="adm-audit-revoke-target">
				<span>訂單 · {orderNo}</span>
			</div>

			<fieldset className="adm-operation-reasons">
				<legend>
					{DUPLICATE_TEXT.legend} <span className="required">*</span>
				</legend>
				<div className="adm-operation-reason-grid">
					{DUPLICATE_CHOICES.map((c) => (
						<label
							className={`adm-operation-reason-card${choice === c.value ? " is-selected" : ""}`}
							key={c.value}
						>
							<input
								type="radio"
								name="duplicate-resolution"
								value={c.value}
								checked={choice === c.value}
								disabled={submitting}
								onChange={() => {
									setChoice(c.value);
									setError(null);
								}}
							/>
							<span>
								<strong>{c.title}</strong>
							</span>
						</label>
					))}
				</div>
			</fieldset>

			<label
				className="form-label"
				htmlFor="duplicate-note"
				style={{ marginTop: 16 }}
			>
				{DUPLICATE_TEXT.noteLabel} <span className="required">*</span>
			</label>
			<textarea
				id="duplicate-note"
				className="form-textarea"
				rows={3}
				value={note}
				disabled={submitting}
				onChange={(e) => {
					setNote(e.target.value);
					setError(null);
				}}
			/>

			<GovernanceNoticeBanner
				notice={error ? { tone: "error", text: error } : null}
			/>
		</Dialog>
	);
}
