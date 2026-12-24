"use client";

import {
	createConnectQueryKey,
	useMutation as useConnectMutation,
} from "@connectrpc/connect-query";
import { PaymentAdminService } from "@hawkr/api/gen/hawkr/admin/payment/v1alpha1/payment_pb";
import type { MoneyValue } from "@hawkr/api/proto/money";
import { useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useState } from "react";
import { Button, Dialog, useToast } from "@/components/UI";
import { runAction } from "@/lib/connect-action";
import { GovernanceNoticeBanner } from "../merchants/[id]/GovernanceNotice";
import {
	EXTERNAL_PAYOUT_TEXT,
	recordExternalPayoutRequest,
} from "./record-external-payout";

export default function RecordExternalPayoutAction({
	paymentOrderId,
	orderNo,
	amount,
	amountText,
}: {
	paymentOrderId: string;
	orderNo: string;
	amount: MoneyValue;
	amountText: string;
}) {
	const queryClient = useQueryClient();
	const { showToast } = useToast();
	const mutation = useConnectMutation(
		PaymentAdminService.method.recordExternalSettlementPayout,
	);
	const [open, setOpen] = useState(false);
	const [transferredOn, setTransferredOn] = useState("");
	const [reference, setReference] = useState("");
	const [error, setError] = useState<string | null>(null);
	const [submitting, setSubmitting] = useState(false);

	const close = () => {
		setOpen(false);
		setTransferredOn("");
		setReference("");
		setError(null);
	};

	const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
		event.preventDefault();
		if (submitting) return;
		const request = recordExternalPayoutRequest(
			paymentOrderId,
			amount,
			transferredOn,
			reference,
		);
		if (!request) return;
		setError(null);
		setSubmitting(true);
		const result = await runAction(() => mutation.mutateAsync(request), {
			fallback: EXTERNAL_PAYOUT_TEXT.failed,
			conflictText: EXTERNAL_PAYOUT_TEXT.conflict,
		});
		setSubmitting(false);
		if (!result.ok) {
			setError(result.text);
			return;
		}
		close();
		showToast(EXTERNAL_PAYOUT_TEXT.success, "success");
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
				{EXTERNAL_PAYOUT_TEXT.button}
			</Button>
			{open && (
				<Dialog
					variant="operation"
					size="revoke"
					title={EXTERNAL_PAYOUT_TEXT.button}
					titleIcon="paid"
					closeLabel="關閉"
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
								{EXTERNAL_PAYOUT_TEXT.cancel}
							</Button>
							<Button type="submit" loading={submitting}>
								{EXTERNAL_PAYOUT_TEXT.button}
							</Button>
						</>
					}
				>
					<div className="adm-audit-revoke-target">
						<span>
							訂單 · {orderNo} · {amountText}
						</span>
					</div>
					<label
						className="form-label"
						htmlFor="external-payout-date"
						style={{ marginTop: 16 }}
					>
						{EXTERNAL_PAYOUT_TEXT.dateLabel} <span className="required">*</span>
					</label>
					<input
						id="external-payout-date"
						type="date"
						className="form-control"
						required
						value={transferredOn}
						disabled={submitting}
						onChange={(e) => {
							setTransferredOn(e.target.value);
							setError(null);
						}}
					/>
					<label
						className="form-label"
						htmlFor="external-payout-reference"
						style={{ marginTop: 16 }}
					>
						{EXTERNAL_PAYOUT_TEXT.referenceLabel}{" "}
						<span className="required">*</span>
					</label>
					<input
						id="external-payout-reference"
						type="text"
						className="form-control"
						required
						maxLength={255}
						value={reference}
						disabled={submitting}
						onChange={(e) => {
							setReference(e.target.value);
							setError(null);
						}}
					/>
					<p className="adm-operation-field-note">
						{EXTERNAL_PAYOUT_TEXT.referenceHint}
					</p>
					<GovernanceNoticeBanner
						notice={error ? { tone: "error", text: error } : null}
					/>
				</Dialog>
			)}
		</>
	);
}
