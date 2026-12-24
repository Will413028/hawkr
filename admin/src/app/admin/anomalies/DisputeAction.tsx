"use client";

import {
	createConnectQueryKey,
	useMutation as useConnectMutation,
} from "@connectrpc/connect-query";
import {
	PaymentAdminService,
	PaymentDisputeAction,
} from "@hawkr/api/gen/hawkr/admin/payment/v1alpha1/payment_pb";
import { useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useState } from "react";
import { Button, Dialog, useToast } from "@/components/UI";
import { runAction } from "@/lib/connect-action";
import { GovernanceNoticeBanner } from "../merchants/[id]/GovernanceNotice";
import {
	absorbDisputeRequest,
	assignDisputeRequest,
	DISPUTE_TEXT,
	type DisputeTarget,
	disputeProblem,
} from "./dispute-list";

export default function DisputeAction({
	action,
	title,
	target,
}: {
	action: PaymentDisputeAction;
	title: string;
	target: DisputeTarget;
}) {
	const [open, setOpen] = useState(false);
	return (
		<>
			<Button variant="outline" size="sm" onClick={() => setOpen(true)}>
				{title}
			</Button>
			{open && (
				<DisputeDialog
					action={action}
					title={title}
					target={target}
					onClose={() => setOpen(false)}
				/>
			)}
		</>
	);
}

function DisputeDialog({
	action,
	title,
	target,
	onClose,
}: {
	action: PaymentDisputeAction;
	title: string;
	target: DisputeTarget;
	onClose: () => void;
}) {
	const queryClient = useQueryClient();
	const { showToast } = useToast();
	const assign = useConnectMutation(
		PaymentAdminService.method.assignPaymentDispute,
	);
	const absorb = useConnectMutation(
		PaymentAdminService.method.setPaymentDisputeAbsorbed,
	);
	const [paymentOrderId, setPaymentOrderId] = useState("");
	const [reason, setReason] = useState("");
	const [error, setError] = useState<string | null>(null);
	const [submitting, setSubmitting] = useState(false);

	const send = (): Promise<unknown> =>
		action === PaymentDisputeAction.ASSIGN
			? assign.mutateAsync(
					assignDisputeRequest(target.disputeId, paymentOrderId, reason),
				)
			: absorb.mutateAsync(
					absorbDisputeRequest(target.disputeId, action, reason),
				);

	const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
		event.preventDefault();
		if (submitting) return;
		const problem = disputeProblem(action, paymentOrderId, reason);
		if (problem) {
			setError(problem);
			return;
		}
		setError(null);
		setSubmitting(true);
		const result = await runAction<unknown>(send, {
			fallback: DISPUTE_TEXT.failed,
			conflictText: DISPUTE_TEXT.failed,
		});
		setSubmitting(false);
		if (!result.ok) {
			setError(result.text);
			return;
		}
		onClose();
		showToast(DISPUTE_TEXT.success, "success");
		void queryClient.invalidateQueries({
			queryKey: createConnectQueryKey({
				schema: PaymentAdminService.method.listPaymentDisputes,
				cardinality: undefined,
			}),
		});
	};

	return (
		<Dialog
			variant="operation"
			size="revoke"
			title={title}
			titleIcon="paid"
			closeLabel="關閉處理爭議視窗"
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
						{DISPUTE_TEXT.cancel}
					</Button>
					<Button type="submit" loading={submitting}>
						{submitting ? DISPUTE_TEXT.submitting : DISPUTE_TEXT.confirm}
					</Button>
				</>
			}
		>
			<div className="adm-audit-revoke-target">
				<span>爭議 · {target.externalDisputeId}</span>
			</div>

			{action === PaymentDisputeAction.ASSIGN && (
				<fieldset className="adm-operation-reasons">
					<legend>
						{DISPUTE_TEXT.orderLegend} <span className="required">*</span>
					</legend>
					<div className="adm-operation-reason-grid">
						{target.choices.map((c) => (
							<label
								className={`adm-operation-reason-card${paymentOrderId === c.paymentOrderId ? " is-selected" : ""}`}
								key={c.paymentOrderId}
							>
								<input
									type="radio"
									name="dispute-order"
									value={c.paymentOrderId}
									checked={paymentOrderId === c.paymentOrderId}
									disabled={submitting}
									onChange={() => {
										setPaymentOrderId(c.paymentOrderId);
										setError(null);
									}}
								/>
								<span>
									<strong>{c.orderNo}</strong>
								</span>
							</label>
						))}
					</div>
				</fieldset>
			)}

			<label
				className="form-label"
				htmlFor="dispute-reason"
				style={{ marginTop: 16 }}
			>
				{DISPUTE_TEXT.reasonLabel} <span className="required">*</span>
			</label>
			<textarea
				id="dispute-reason"
				className="form-textarea"
				rows={3}
				value={reason}
				disabled={submitting}
				onChange={(e) => {
					setReason(e.target.value);
					setError(null);
				}}
			/>

			<GovernanceNoticeBanner
				notice={error ? { tone: "error", text: error } : null}
			/>
		</Dialog>
	);
}
