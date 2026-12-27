"use client";

import type { Measure } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import { useState } from "react";
import { Button, Dialog } from "@/components/UI";
import { connectErrorText } from "@/lib/error-text";
import { GovernanceNoticeBanner } from "../../merchants/[id]/GovernanceNotice";
import { STATEMENT_MAX_LENGTH } from "../../merchants/[id]/measure";
import {
	canBeUntilLifted,
	endTimeField,
	initialUpdateForm,
	rebaseForm,
	statementLockReasons,
	type UpdateForm,
	updatePaths,
	validateUpdate,
} from "../measure-actions";

interface UpdateMeasureDialogProps {
	measure: Measure;
	onClose: () => void;

	onConfirm: (form: UpdateForm, baseline: UpdateForm) => Promise<void>;
}

export default function UpdateMeasureDialog({
	measure,
	onClose,
	onConfirm,
}: UpdateMeasureDialogProps) {
	const [baseline, setBaseline] = useState<UpdateForm>(() =>
		initialUpdateForm(measure),
	);
	const [form, setForm] = useState<UpdateForm>(() =>
		initialUpdateForm(measure),
	);
	const [seenEtag, setSeenEtag] = useState(measure.etag);
	if (seenEtag !== measure.etag) {
		const next = rebaseForm(measure, baseline, form);
		setSeenEtag(measure.etag);
		setBaseline(next.baseline);
		setForm(next.form);
	}
	const [error, setError] = useState<string | null>(null);
	const [submitting, setSubmitting] = useState(false);

	const changed = updatePaths(measure, form, baseline).length > 0;
	const statementReasons = statementLockReasons(measure);
	const endField = endTimeField(measure, new Date());
	const buyer = measure.buyerId !== "";

	const submit = async () => {
		if (submitting || !changed) return;
		const invalid = validateUpdate(measure, form, baseline, new Date());
		if (invalid) {
			setError(invalid);
			return;
		}
		setError(null);
		setSubmitting(true);
		try {
			await onConfirm(form, baseline);
		} catch (caught) {
			setError(
				connectErrorText(
					caught,
					"修改失敗，措施沒有變動；請確認網路狀態後再試一次。",
				),
			);
			setSubmitting(false);
		}
	};

	const edit = (patch: Partial<UpdateForm>) => {
		setForm((f) => ({ ...f, ...patch }));
		setError(null);
	};

	return (
		<Dialog
			title="修改措施"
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
						disabled={submitting || !changed}
					>
						{submitting ? "送出中…" : "確認修改"}
					</Button>
				</>
			}
		>
			<label className="form-label" htmlFor="update-measure-statement">
				給{buyer ? "買家" : "賣家"}的理由
			</label>
			<textarea
				id="update-measure-statement"
				className="form-textarea"
				rows={4}
				value={form.statement}
				disabled={submitting || !measure.canUpdateStatement}
				aria-describedby={
					statementReasons.length > 0
						? "update-measure-statement-reasons"
						: undefined
				}
				onChange={(e) => edit({ statement: e.target.value })}
			/>
			{statementReasons.length > 0 ? (
				<ul
					id="update-measure-statement-reasons"
					className="adm-operation-field-note"
				>
					{statementReasons.map((text) => (
						<li key={text}>{text}</li>
					))}
				</ul>
			) : (
				<p className="adm-operation-field-note">
					最多 {STATEMENT_MAX_LENGTH} 字。
				</p>
			)}
			{canBeUntilLifted(measure) && (
				<>
					<label
						className="form-label"
						htmlFor="update-measure-period"
						style={{ marginTop: 16 }}
					>
						期限
					</label>
					<select
						id="update-measure-period"
						className="form-select"
						value={form.untilLifted ? "lifted" : "until"}
						disabled={submitting || endField.disabled}
						onChange={(e) =>
							edit(
								e.target.value === "lifted"
									? { untilLifted: true, endTime: "" }
									: { untilLifted: false, endTime: baseline.endTime },
							)
						}
					>
						<option value="until">指定到期時間</option>
						<option
							value="lifted"
							disabled={!measure.canExtend && !baseline.untilLifted}
						>
							直到解除
						</option>
					</select>
				</>
			)}
			<label
				className="form-label"
				htmlFor="update-measure-end-time"
				style={{ marginTop: 16 }}
			>
				結束時間
			</label>
			<input
				id="update-measure-end-time"
				type="datetime-local"
				className="form-control"
				value={form.endTime}
				min={endField.min}
				max={endField.max}
				disabled={submitting || endField.disabled || form.untilLifted}
				aria-describedby={
					endField.reasons.length > 0
						? "update-measure-end-time-reasons"
						: undefined
				}
				onChange={(e) => edit({ endTime: e.target.value })}
			/>
			{endField.reasons.length > 0 && (
				<ul
					id="update-measure-end-time-reasons"
					className="adm-operation-field-note"
				>
					{endField.reasons.map((text) => (
						<li key={text}>{text}</li>
					))}
				</ul>
			)}
			<p className="adm-operation-field-note">
				{buyer
					? "買家會看到新的期間，並產生新的版本"
					: "賣家會看到新的理由與期間，並產生新的版本"}
			</p>
			<GovernanceNoticeBanner
				notice={error ? { tone: "error", text: error } : null}
			/>
		</Dialog>
	);
}
