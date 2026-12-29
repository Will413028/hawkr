"use client";

import type { Measure } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import { useState } from "react";
import { LiftCorrectionField } from "@/app/admin/governance/LiftCorrectionField";
import {
	EMPTY_LIFT_FORM,
	liftCorrection,
	liftFormReady,
} from "@/app/admin/governance/lift-correction";
import { Button, Dialog } from "@/components/UI";
import { connectErrorText } from "@/lib/error-text";
import { GovernanceNoticeBanner } from "../../merchants/[id]/GovernanceNotice";
import { isBuyerTakedown } from "../../merchants/[id]/measure";
import {
	BUYER_TAKEDOWN_ACCEPT_LABEL,
	canSubmitDecision,
	DECIDE_REJECT_LABEL,
	DECIDE_REVOKE_FINDINGS_LABEL,
	DECISION_REASON_MAX_LENGTH,
	type DecideForm,
	type DecideKind,
	decideAcceptLabel,
	decideReasonLabel,
	decideTitle,
	REMEDIATION_REJECT_HINT,
	validateDecision,
} from "../measure-actions";

interface DecideMeasureRequestDialogProps {
	kind: DecideKind;
	measure: Measure;
	onClose: () => void;

	onConfirm: (form: DecideForm) => Promise<void>;
}

export default function DecideMeasureRequestDialog({
	kind,
	measure,
	onClose,
	onConfirm,
}: DecideMeasureRequestDialogProps) {
	const [accept, setAccept] = useState<boolean | null>(null);
	const [reason, setReason] = useState("");
	const [revokeFindings, setRevokeFindings] = useState(false);
	const [lift, setLift] = useState(EMPTY_LIFT_FORM);
	const [error, setError] = useState<string | null>(null);
	const [submitting, setSubmitting] = useState(false);

	const needsLiftReason =
		kind === "appeal" && accept === true && measure.liftReasonRequired;
	const form: DecideForm = {
		accept,
		reason,
		revokeFindings,
		...(needsLiftReason ? { correction: liftCorrection(lift) } : {}),
	};
	const ready =
		canSubmitDecision(form) && (!needsLiftReason || liftFormReady(lift));
	const edited = () => setError(null);

	const submit = async () => {
		if (submitting || !ready) return;
		const invalid = validateDecision(form);
		if (invalid) {
			setError(invalid);
			return;
		}
		setError(null);
		setSubmitting(true);
		try {
			await onConfirm(form);
		} catch (caught) {
			setError(
				connectErrorText(
					caught,
					"裁定失敗，措施沒有變動；請確認網路狀態後再試一次。",
				),
			);
			setSubmitting(false);
		}
	};

	const party = measure.buyerId ? "買家" : "賣家";
	const acceptLabel = isBuyerTakedown(measure)
		? BUYER_TAKEDOWN_ACCEPT_LABEL
		: decideAcceptLabel(kind);

	const showRevokeFindings =
		kind === "appeal" && accept === true && measure.canRevokeFindings === true;
	const reasonError = reason.trim() === "" ? undefined : validateDecision(form);
	const shownError = error ?? reasonError ?? null;

	return (
		<Dialog
			title={decideTitle(kind)}
			onClose={onClose}
			busy={submitting}
			footer={
				<>
					<Button variant="outline" onClick={onClose} disabled={submitting}>
						取消
					</Button>
					<Button
						variant="primary"
						onClick={submit}
						disabled={submitting || !ready}
					>
						{submitting ? "送出中…" : "確認裁定"}
					</Button>
				</>
			}
		>
			<div role="radiogroup" aria-label={decideTitle(kind)}>
				{[
					{ value: true, label: acceptLabel },
					{ value: false, label: DECIDE_REJECT_LABEL },
				].map((option) => (
					<label
						key={String(option.value)}
						style={{
							display: "flex",
							gap: 8,
							alignItems: "center",
							minHeight: 44,
						}}
					>
						<input
							type="radio"
							name="decide-measure-request"
							checked={accept === option.value}
							disabled={submitting}
							onChange={() => {
								setAccept(option.value);
								edited();
							}}
						/>
						<span>{option.label}</span>
					</label>
				))}
			</div>
			{kind === "remediation" && accept === false && (
				<p className="adm-operation-field-note" role="status">
					{REMEDIATION_REJECT_HINT}
				</p>
			)}
			{needsLiftReason && (
				<LiftCorrectionField
					subject={{ case: "measureId", value: measure.id }}
					value={lift}
					disabled={submitting}
					failure={error}
					onChange={(value) => {
						setLift(value);
						if (value.reason !== lift.reason) edited();
					}}
				/>
			)}
			<label
				className="form-label"
				htmlFor="decide-measure-request-reason"
				style={{ marginTop: 16 }}
			>
				{decideReasonLabel(party)} <span className="required">*</span>
			</label>
			<textarea
				id="decide-measure-request-reason"
				className="form-textarea"
				rows={4}
				value={reason}
				disabled={submitting}
				onChange={(e) => {
					setReason(e.target.value);
					edited();
				}}
			/>
			<p className="adm-operation-field-note">
				最多 {DECISION_REASON_MAX_LENGTH} 字。
			</p>
			{showRevokeFindings && (
				<label
					style={{
						display: "flex",
						gap: 8,
						alignItems: "center",
						minHeight: 44,
					}}
				>
					<input
						type="checkbox"
						checked={revokeFindings}
						disabled={submitting}
						onChange={(e) => {
							setRevokeFindings(e.target.checked);
							edited();
						}}
					/>
					<span>{DECIDE_REVOKE_FINDINGS_LABEL}</span>
				</label>
			)}
			<GovernanceNoticeBanner
				notice={shownError ? { tone: "error", text: shownError } : null}
			/>
		</Dialog>
	);
}
