"use client";

import type { MessageInitShape } from "@bufbuild/protobuf";
import type { CreateMeasureRequestSchema } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/governance_pb";
import type { TerminationOption } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/measure_pb";
import { TerminationGround } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import { useRef, useState } from "react";
import { Button, Dialog } from "@/components/UI";
import { actionErrorText } from "@/lib/connect-action";
import CitedFindingsField from "./CitedFindingsField";
import { GovernanceNoticeBanner } from "./GovernanceNotice";
import {
	buildCreateTermination,
	CANCEL_UNSHIPPED_LABEL,
	CANCEL_UNSHIPPED_NOTE,
	cancelUnshippedChecked,
	citedFindingsFieldFor,
	MEASURE_CONFLICT_TEXT,
	NOTE_MAX_LENGTH,
	type RequestIdSlot,
	requestIdFor,
	STATEMENT_MAX_LENGTH,
	sourceAuthorityOrderNote,
	type TerminationChoice,
	terminationExplanation,
	terminationGroundLabel,
	terminationRequestKey,
	validateTermination,
} from "./measure";

interface CreateTerminationDialogProps {
	storeId: string;

	accountId: string;

	sourceMeasureId?: string;

	sourceCancels?: boolean;

	sourceCaseId?: string;

	sourceAuthorityOrder?: { id: string; documentNo: string };

	options?: readonly TerminationOption[];
	onClose: () => void;

	onConfirm: (
		request: MessageInitShape<typeof CreateMeasureRequestSchema>,
	) => Promise<void>;
}

export default function CreateTerminationDialog({
	storeId,
	accountId,
	sourceMeasureId = "",
	sourceCancels = false,
	sourceCaseId,
	sourceAuthorityOrder,
	options = [],
	onClose,
	onConfirm,
}: CreateTerminationDialogProps) {
	const linked = sourceMeasureId !== "";
	const requestIdRef = useRef<RequestIdSlot | null>(null);
	const [ground, setGround] = useState<TerminationGround>(
		linked
			? (options[0]?.ground ?? TerminationGround.UNSPECIFIED)
			: TerminationGround.UNSPECIFIED,
	);
	const [statement, setStatement] = useState("");
	const [note, setNote] = useState("");
	const [citedFindingIds, setCitedFindingIds] = useState<string[]>([]);
	const [cancelOverride, setCancelOverride] = useState<boolean | undefined>();
	const [error, setError] = useState<string | null>(null);
	const [submitting, setSubmitting] = useState(false);

	const option = options.find((o) => o.ground === ground);
	const choice: TerminationChoice | undefined = !option
		? undefined
		: linked
			? { from: "linked", option, sourceMeasureId }
			: { from: "available", option, citedFindingIds };
	const citedField = option ? citedFindingsFieldFor(option) : undefined;

	const submit = async () => {
		if (submitting) return;
		const form = {
			choice,
			statement,
			note,
			sourceCaseId,
			sourceAuthorityOrderId: sourceAuthorityOrder?.id,
			cancelOverride,
		};
		const checked = validateTermination(form);
		if (checked.error !== undefined) {
			setError(checked.error);
			return;
		}
		const sendable = checked.form;
		setError(null);
		setSubmitting(true);
		const key = terminationRequestKey(storeId, sendable);
		const slot = requestIdFor(requestIdRef.current, key, () =>
			crypto.randomUUID(),
		);
		requestIdRef.current = slot;
		try {
			await onConfirm(buildCreateTermination(slot.id, storeId, sendable));
		} catch (caught) {
			setError(
				actionErrorText(
					caught,
					"建立失敗，賣家狀態沒有變動；請確認網路狀態後再試一次。",
					MEASURE_CONFLICT_TEXT,
				),
			);
			setSubmitting(false);
		}
	};

	const edited = () => setError(null);
	const explanation = terminationExplanation(option);

	return (
		<Dialog
			title="終止合作"
			closeLabel="關閉"
			describedBy="create-termination-modal-explanation"
			onClose={onClose}
			busy={submitting}
			footer={
				<>
					<Button variant="outline" onClick={onClose} disabled={submitting}>
						取消
					</Button>
					<Button variant="danger" onClick={submit} disabled={submitting}>
						{submitting ? "建立中…" : "確認建立"}
					</Button>
				</>
			}
		>
			{sourceCaseId && (
				<p
					className="adm-operation-field-note"
					id="create-termination-source-case"
				>
					這個措施會記為案件 {sourceCaseId} 導出的措施。
				</p>
			)}
			{sourceAuthorityOrder && (
				<p
					className="adm-operation-field-note"
					id="create-termination-source-authority-order"
				>
					{sourceAuthorityOrderNote(sourceAuthorityOrder.documentNo)}
				</p>
			)}
			<div className="audit-notice rejected" style={{ marginBottom: 16 }}>
				<div className="audit-notice-icon">
					<MaterialSymbol name="error" fill />
				</div>
				<div className="audit-notice-content">
					<div
						className="audit-notice-text"
						id="create-termination-modal-explanation"
					>
						{explanation.length === 0
							? "請先選擇終止事由。"
							: explanation.map((line) => <p key={line}>{line}</p>)}
					</div>
				</div>
			</div>
			<label className="form-label" htmlFor="create-termination-ground">
				終止事由 <span className="required">*</span>
			</label>
			<select
				id="create-termination-ground"
				className="form-select"
				value={ground}
				disabled={submitting || linked}
				onChange={(e) => {
					setGround(Number(e.target.value) as TerminationGround);
					edited();
				}}
			>
				{!linked && (
					<option value={TerminationGround.UNSPECIFIED}>請選擇</option>
				)}
				{options.map((o) => (
					<option key={o.ground} value={o.ground}>
						{terminationGroundLabel(o.ground)}
					</option>
				))}
			</select>
			{linked && (
				<p className="adm-operation-field-note">來源措施：{sourceMeasureId}</p>
			)}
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
					id="create-termination-cancel-unshipped"
					checked={cancelUnshippedChecked(
						choice,
						cancelOverride,
						sourceCancels,
					)}
					disabled={submitting}
					onChange={(e) => {
						setCancelOverride(e.target.checked);
						edited();
					}}
				/>
				<span>{CANCEL_UNSHIPPED_LABEL}</span>
			</label>
			<p className="adm-operation-field-note">{CANCEL_UNSHIPPED_NOTE}</p>
			{!linked && citedField && (
				<CitedFindingsField
					account={{ status: "ready", accountId }}
					selected={citedFindingIds}
					disabled={submitting}
					required={citedField.required}
					emptyText={citedField.emptyText}
					noteText={citedField.noteText}
					onChange={(ids) => {
						setCitedFindingIds(ids);
						edited();
					}}
				/>
			)}
			<label
				className="form-label"
				htmlFor="create-termination-statement"
				style={{ marginTop: 16 }}
			>
				給賣家的理由 <span className="required">*</span>
			</label>
			<textarea
				id="create-termination-statement"
				className="form-textarea"
				rows={3}
				value={statement}
				disabled={submitting}
				onChange={(e) => {
					setStatement(e.target.value);
					edited();
				}}
			/>
			<p className="adm-operation-field-note">
				賣家看得到；最多 {STATEMENT_MAX_LENGTH} 字。
			</p>
			<label
				className="form-label"
				htmlFor="create-termination-note"
				style={{ marginTop: 16 }}
			>
				內部註記 <span className="required">*</span>
			</label>
			<textarea
				id="create-termination-note"
				className="form-textarea"
				rows={3}
				value={note}
				disabled={submitting}
				onChange={(e) => {
					setNote(e.target.value);
					edited();
				}}
			/>
			<p className="adm-operation-field-note">
				賣家看不到；最多 {NOTE_MAX_LENGTH} 字。
			</p>
			<GovernanceNoticeBanner
				notice={error ? { tone: "error", text: error } : null}
			/>
		</Dialog>
	);
}
