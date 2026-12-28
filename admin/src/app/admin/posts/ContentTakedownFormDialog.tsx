"use client";

import type { MessageInitShape } from "@bufbuild/protobuf";
import {
	type RequestIdSlot,
	requestIdFor,
} from "@hawkr/api/connect/request-id";
import type { CreateMeasureRequestSchema } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import type { SubjectKind } from "@hawkr/api/gen/hawkr/common/v1alpha1/subject_kind_pb";
import { ViolationSeverity } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { useRef, useState } from "react";
import { GovernanceNoticeBanner } from "@/app/admin/merchants/[id]/GovernanceNotice";
import {
	MEASURE_CONFLICT_TEXT,
	NOTE_MAX_LENGTH,
	STATEMENT_MAX_LENGTH,
	violationSeverityText,
} from "@/app/admin/merchants/[id]/measure";
import { VIOLATION_SEVERITY_OPTIONS } from "@/app/admin/merchants/[id]/violation-measure";
import { Button, Dialog } from "@/components/UI";
import { actionErrorText } from "@/lib/connect-action";
import {
	categoriesForSubjectKinds,
	policyCategoryText,
} from "@/lib/policy-category";
import {
	buildTakedown,
	type TakedownForm,
	type TakedownTarget,
	takedownRequestKey,
	validateTakedown,
} from "./post-actions";

interface Props {
	target: TakedownTarget;
	kind: SubjectKind;
	title: string;
	description: string;
	failureMessage: string;
	onClose: () => void;
	onConfirm: (
		request: MessageInitShape<typeof CreateMeasureRequestSchema>,
	) => Promise<void>;
}

export default function ContentTakedownFormDialog({
	target,
	kind,
	title,
	description,
	failureMessage,
	onClose,
	onConfirm,
}: Props) {
	const requestIdRef = useRef<RequestIdSlot | null>(null);
	const [category, setCategory] = useState<PolicyCategory>(
		PolicyCategory.UNSPECIFIED,
	);
	const [severity, setSeverity] = useState<ViolationSeverity>(
		ViolationSeverity.UNSPECIFIED,
	);
	const [statement, setStatement] = useState("");
	const [note, setNote] = useState("");
	const [error, setError] = useState<string | null>(null);
	const [submitting, setSubmitting] = useState(false);
	const edited = () => setError(null);
	const categories = categoriesForSubjectKinds([kind]);

	const submit = async () => {
		if (submitting) return;
		const form: TakedownForm = { category, severity, statement, note };
		const invalid = validateTakedown(form, kind);
		if (invalid) {
			setError(invalid);
			return;
		}
		setError(null);
		setSubmitting(true);
		const key = takedownRequestKey(target, form);
		const slot = requestIdFor(requestIdRef.current, key, () =>
			crypto.randomUUID(),
		);
		requestIdRef.current = slot;
		try {
			await onConfirm(buildTakedown(slot.id, target, form, kind));
		} catch (caught) {
			setError(actionErrorText(caught, failureMessage, MEASURE_CONFLICT_TEXT));
			setSubmitting(false);
		}
	};

	return (
		<Dialog
			title={title}
			closeLabel="關閉"
			onClose={onClose}
			busy={submitting}
			footer={
				<>
					<Button variant="outline" onClick={onClose} disabled={submitting}>
						取消
					</Button>
					<Button variant="danger" onClick={submit} disabled={submitting}>
						{submitting ? "下架中…" : "確認下架"}
					</Button>
				</>
			}
		>
			<p className="adm-operation-field-note">{description}</p>
			<label className="form-label" htmlFor="takedown-category">
				類別 <span className="required">*</span>
			</label>
			<select
				id="takedown-category"
				className="form-select"
				value={category}
				disabled={submitting}
				onChange={(e) => {
					setCategory(Number(e.target.value) as PolicyCategory);
					edited();
				}}
			>
				<option value={PolicyCategory.UNSPECIFIED}>請選擇</option>
				{categories.map((option) => (
					<option key={option} value={option}>
						{policyCategoryText(option)}
					</option>
				))}
			</select>
			<label
				className="form-label"
				htmlFor="takedown-severity"
				style={{ marginTop: 16 }}
			>
				嚴重度 <span className="required">*</span>
			</label>
			<select
				id="takedown-severity"
				className="form-select"
				value={severity}
				disabled={submitting}
				onChange={(e) => {
					setSeverity(Number(e.target.value) as ViolationSeverity);
					edited();
				}}
			>
				<option value={ViolationSeverity.UNSPECIFIED}>請選擇</option>
				{VIOLATION_SEVERITY_OPTIONS.map((option) => (
					<option key={option} value={option}>
						{violationSeverityText(option)}
					</option>
				))}
			</select>
			<label
				className="form-label"
				htmlFor="takedown-statement"
				style={{ marginTop: 16 }}
			>
				給賣家的理由 <span className="required">*</span>
			</label>
			<textarea
				id="takedown-statement"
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
				htmlFor="takedown-note"
				style={{ marginTop: 16 }}
			>
				內部註記 <span className="required">*</span>
			</label>
			<textarea
				id="takedown-note"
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
