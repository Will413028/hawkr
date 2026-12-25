"use client";

import {
	createConnectQueryKey,
	useMutation as useConnectMutation,
} from "@connectrpc/connect-query";
import { OrderingAdminService } from "@hawkr/api/gen/hawkr/admin/ordering/v1alpha1/ordering_pb";
import { PaymentAdminService } from "@hawkr/api/gen/hawkr/admin/payment/v1alpha1/payment_pb";
import { useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useState } from "react";
import { Button, Dialog, useToast } from "@/components/UI";
import { runAction } from "@/lib/connect-action";
import { GovernanceNoticeBanner } from "../merchants/[id]/GovernanceNotice";
import {
	blockedText,
	disputeRequest,
	EMPTY_HANDLE_DRAFT,
	externalRequest,
	HANDLE_TEXT,
	type HandleDraft,
	type HandleTarget,
	handleProblem,
	REFUND_CHOICES,
	retryRequest,
	waiveRequest,
} from "./handle-refund";

export default function HandleRefundAction({
	target,
}: {
	target: HandleTarget;
}) {
	const [open, setOpen] = useState(false);
	return (
		<>
			<Button variant="outline" size="sm" onClick={() => setOpen(true)}>
				{HANDLE_TEXT.button}
			</Button>
			{open && (
				<HandleRefundDialog target={target} onClose={() => setOpen(false)} />
			)}
		</>
	);
}

function HandleRefundDialog({
	target,
	onClose,
}: {
	target: HandleTarget;
	onClose: () => void;
}) {
	const queryClient = useQueryClient();
	const { showToast } = useToast();
	const retry = useConnectMutation(
		PaymentAdminService.method.retryPaymentRefund,
	);
	const external = useConnectMutation(
		PaymentAdminService.method.recordExternalPaymentRefund,
	);
	const dispute = useConnectMutation(
		PaymentAdminService.method.recordPaymentRefundDisputeRecovery,
	);
	const waive = useConnectMutation(
		OrderingAdminService.method.waiveOrderRefund,
	);
	const [draft, setDraft] = useState<HandleDraft>(EMPTY_HANDLE_DRAFT);
	const [error, setError] = useState<string | null>(null);
	const [submitting, setSubmitting] = useState(false);

	const change = (patch: Partial<HandleDraft>) => {
		setDraft((d) => ({ ...d, ...patch }));
		setError(null);
	};

	const send = () => {
		switch (draft.choice) {
			case "retry":
				return retry.mutateAsync(retryRequest(draft, target));
			case "external":
				return external.mutateAsync(externalRequest(draft, target));
			case "dispute":
				return dispute.mutateAsync(disputeRequest(draft, target));
			default:
				return waive.mutateAsync(waiveRequest(draft, target));
		}
	};

	const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
		event.preventDefault();
		if (submitting) return;
		const problem = handleProblem(draft, target);
		if (problem) {
			setError(problem);
			return;
		}
		setError(null);
		setSubmitting(true);
		const result = await runAction<unknown>(send, {
			fallback: HANDLE_TEXT.failed,
			conflictText: HANDLE_TEXT.failed,
		});
		setSubmitting(false);
		if (!result.ok) {
			setError(result.text);
			return;
		}
		onClose();
		showToast(HANDLE_TEXT.success, "success");
		void queryClient.invalidateQueries({
			queryKey: createConnectQueryKey({
				schema: PaymentAdminService.method.listPaymentRefunds,
				cardinality: undefined,
			}),
		});
	};

	const textField = (
		id: string,
		label: string,
		value: string,
		onValue: (value: string) => void,
		type: "text" | "date" = "text",
	) => (
		<>
			<label className="form-label" htmlFor={id} style={{ marginTop: 16 }}>
				{label} <span className="required">*</span>
			</label>
			<input
				id={id}
				className="form-input"
				type={type}
				autoComplete="off"
				value={value}
				disabled={submitting}
				onChange={(e) => onValue(e.target.value)}
			/>
		</>
	);

	return (
		<Dialog
			variant="operation"
			size="revoke"
			title={HANDLE_TEXT.title}
			titleIcon="paid"
			description={HANDLE_TEXT.description}
			closeLabel="關閉處理退款視窗"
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
						{HANDLE_TEXT.cancel}
					</Button>
					<Button type="submit" loading={submitting}>
						{submitting ? HANDLE_TEXT.submitting : HANDLE_TEXT.confirm}
					</Button>
				</>
			}
		>
			<div className="adm-audit-revoke-target">
				<span>退款 · {target.refundId}</span>
			</div>

			<fieldset className="adm-operation-reasons">
				<legend>
					{HANDLE_TEXT.legend} <span className="required">*</span>
				</legend>
				<div className="adm-operation-reason-grid">
					{REFUND_CHOICES.map((c) => {
						const blocked = blockedText(c.value, target);
						return (
							<label
								className={`adm-operation-reason-card${draft.choice === c.value ? " is-selected" : ""}`}
								key={c.value}
							>
								<input
									type="radio"
									name="refund-choice"
									value={c.value}
									checked={draft.choice === c.value}
									disabled={submitting || !target.actions.includes(c.action)}
									onChange={() => change({ choice: c.value })}
								/>
								<span>
									<strong>{c.title}</strong>
									<small>{c.note}</small>
									{blocked && <small>{blocked}</small>}
								</span>
							</label>
						);
					})}
				</div>
			</fieldset>

			{draft.choice === "retry" && (
				<>
					{target.retryRequiresConfirmation && (
						<label
							style={{
								display: "flex",
								alignItems: "center",
								gap: 6,
								marginTop: 16,
							}}
						>
							<input
								id="refund-confirmed"
								type="checkbox"
								checked={draft.confirmed}
								disabled={submitting}
								onChange={(e) => change({ confirmed: e.target.checked })}
							/>
							{HANDLE_TEXT.confirmedAtProvider}
						</label>
					)}
					<label
						className="form-label"
						htmlFor="refund-note"
						style={{ marginTop: 16 }}
					>
						{HANDLE_TEXT.noteLabel} <span className="required">*</span>
					</label>
					<textarea
						id="refund-note"
						className="form-textarea"
						rows={3}
						value={draft.note}
						disabled={submitting}
						onChange={(e) => change({ note: e.target.value })}
					/>
				</>
			)}

			{draft.choice === "external" && (
				<>
					{textField(
						"refund-transferred-on",
						HANDLE_TEXT.transferredOnLabel,
						draft.transferredOn,
						(transferredOn) => change({ transferredOn }),
						"date",
					)}
					{textField(
						"refund-reference",
						HANDLE_TEXT.referenceLabel,
						draft.reference,
						(reference) => change({ reference }),
					)}
					<p className="adm-operation-field-note">
						{HANDLE_TEXT.referenceHint}
					</p>
				</>
			)}

			{draft.choice === "dispute" &&
				textField(
					"refund-dispute",
					HANDLE_TEXT.disputeLabel,
					draft.disputeId,
					(disputeId) => change({ disputeId }),
				)}

			{draft.choice === "waive" &&
				textField(
					"refund-reason",
					HANDLE_TEXT.reasonLabel,
					draft.reason,
					(reason) => change({ reason }),
				)}

			<GovernanceNoticeBanner
				notice={error ? { tone: "error", text: error } : null}
			/>
		</Dialog>
	);
}
