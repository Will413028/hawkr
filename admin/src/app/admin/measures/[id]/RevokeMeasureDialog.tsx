"use client";

import type { MessageInitShape } from "@bufbuild/protobuf";
import {
	AdminRevokeReason,
	type LiftCorrectionSchema,
	type Measure,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import { type ReactNode, useState } from "react";
import { LiftCorrectionField } from "@/app/admin/governance/LiftCorrectionField";
import {
	EMPTY_LIFT_FORM,
	liftCorrection,
	liftFormReady,
} from "@/app/admin/governance/lift-correction";
import { Button, Dialog } from "@/components/UI";
import { connectErrorText } from "@/lib/error-text";
import { GovernanceNoticeBanner } from "../../merchants/[id]/GovernanceNotice";
import { adminRevokeReasonLabel } from "../../merchants/[id]/measure";
import {
	DECIDE_REVOKE_FINDINGS_LABEL,
	isRevokeOption,
	REVOKE_REASON_OPTIONS,
} from "../measure-actions";

interface RevokeMeasureDialogProps {
	measure: Measure;

	impact?: ReactNode;
	onClose: () => void;

	onConfirm: (
		reason: AdminRevokeReason,
		revokeFindings: boolean,
		correction?: MessageInitShape<typeof LiftCorrectionSchema>,
	) => Promise<void>;
}

export default function RevokeMeasureDialog({
	measure,
	impact,
	onClose,
	onConfirm,
}: RevokeMeasureDialogProps) {
	const [reason, setReason] = useState<AdminRevokeReason>(
		AdminRevokeReason.UNSPECIFIED,
	);
	const [revokeFindings, setRevokeFindings] = useState(false);
	const [lift, setLift] = useState(EMPTY_LIFT_FORM);
	const [error, setError] = useState<string | null>(null);
	const [submitting, setSubmitting] = useState(false);

	const valid =
		isRevokeOption(reason) &&
		(!measure.liftReasonRequired || liftFormReady(lift));

	const submit = async () => {
		if (submitting || !valid) return;
		setError(null);
		setSubmitting(true);
		try {
			await (measure.liftReasonRequired
				? onConfirm(reason, revokeFindings, liftCorrection(lift))
				: onConfirm(reason, revokeFindings));
		} catch (caught) {
			setError(
				connectErrorText(
					caught,
					"撤銷失敗，措施沒有變動；請確認網路狀態後再試一次。",
				),
			);
			setSubmitting(false);
		}
	};

	return (
		<Dialog
			title="撤銷措施"
			onClose={onClose}
			busy={submitting}
			footer={
				<>
					<Button variant="outline" onClick={onClose} disabled={submitting}>
						取消
					</Button>
					<Button
						variant="danger"
						onClick={submit}
						disabled={submitting || !valid}
					>
						{submitting ? "撤銷中…" : "確認撤銷"}
					</Button>
				</>
			}
		>
			{impact}
			<label className="form-label" htmlFor="revoke-measure-reason">
				撤銷原因 <span className="required">*</span>
			</label>
			<select
				id="revoke-measure-reason"
				className="form-select"
				value={reason}
				disabled={submitting}
				onChange={(e) => {
					setReason(Number(e.target.value) as AdminRevokeReason);
					setError(null);
				}}
			>
				<option value={AdminRevokeReason.UNSPECIFIED}>請選擇</option>
				{REVOKE_REASON_OPTIONS.map((option) => (
					<option key={option} value={option}>
						{adminRevokeReasonLabel(option)}
					</option>
				))}
			</select>
			{measure.canRevokeFindings && (
				<label
					style={{
						display: "flex",
						gap: 8,
						alignItems: "center",
						minHeight: 44,
						marginTop: 16,
					}}
				>
					<input
						type="checkbox"
						checked={revokeFindings}
						disabled={submitting}
						onChange={(e) => {
							setRevokeFindings(e.target.checked);
							setError(null);
						}}
					/>
					<span>{DECIDE_REVOKE_FINDINGS_LABEL}</span>
				</label>
			)}
			{measure.liftReasonRequired && (
				<LiftCorrectionField
					subject={{ case: "measureId", value: measure.id }}
					value={lift}
					disabled={submitting}
					failure={error}
					onChange={(value) => {
						setLift(value);
						if (value.reason !== lift.reason) setError(null);
					}}
				/>
			)}
			<GovernanceNoticeBanner
				notice={error ? { tone: "error", text: error } : null}
			/>
		</Dialog>
	);
}
