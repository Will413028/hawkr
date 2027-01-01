"use client";

import type { MessageInitShape } from "@bufbuild/protobuf";
import type {
	CaseReport,
	MarkReportRequestSchema,
	ReportMark,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { useState } from "react";
import { GovernanceNoticeBanner } from "@/app/admin/merchants/[id]/GovernanceNotice";
import { Button, Dialog } from "@/components/UI";
import { connectErrorText } from "@/lib/error-text";
import {
	buildMarkReport,
	MARK_FAILED_TEXT,
	MARK_OPTIONS,
	type MarkChoice,
	reportMarkText,
} from "../../case-actions";
import { ReporterName } from "../../ReporterName";

interface MarkReportDialogProps {
	report: CaseReport;
	etag: string;
	onClose: () => void;

	onConfirm: (
		request: MessageInitShape<typeof MarkReportRequestSchema>,
	) => Promise<void>;
}

export default function MarkReportDialog({
	report,
	etag,
	onClose,
	onConfirm,
}: MarkReportDialogProps) {
	const [choice, setChoice] = useState<MarkChoice>("");
	const [error, setError] = useState<string | null>(null);
	const [submitting, setSubmitting] = useState(false);

	const submit = async () => {
		if (submitting) return;
		if (choice === "") {
			setError("請選擇標記。");
			return;
		}
		setError(null);
		setSubmitting(true);
		try {
			await onConfirm(buildMarkReport(report.id, etag, choice));
		} catch (caught) {
			setError(connectErrorText(caught, MARK_FAILED_TEXT));
			setSubmitting(false);
		}
	};

	return (
		<Dialog
			title="標記檢舉"
			closeLabel="關閉"
			onClose={onClose}
			busy={submitting}
			footer={
				<>
					<Button variant="outline" onClick={onClose} disabled={submitting}>
						取消
					</Button>
					<Button variant="primary" onClick={submit} disabled={submitting}>
						{submitting ? "送出中…" : "確認標記"}
					</Button>
				</>
			}
		>
			<p className="adm-operation-field-note">
				<ReporterName report={report} />
			</p>
			<label className="form-label" htmlFor="mark-report-choice">
				標記 <span className="required">*</span>
			</label>
			<select
				id="mark-report-choice"
				className="form-select"
				value={choice}
				disabled={submitting}
				onChange={(e) => {
					const { value } = e.target;
					setChoice(
						value === "" || value === "clear"
							? value
							: (Number(value) as ReportMark),
					);
					setError(null);
				}}
			>
				<option value="">請選擇</option>
				{MARK_OPTIONS.map((option) => (
					<option key={option} value={option}>
						{reportMarkText(option)}
					</option>
				))}
				{report.mark !== undefined && <option value="clear">清除標記</option>}
			</select>
			<p className="adm-operation-field-note">
				內容不足：檢舉人立即看到，補充後標記清除。重複檢舉與濫用檢舉：結案後檢舉人才看到。
			</p>
			<GovernanceNoticeBanner
				notice={error ? { tone: "error", text: error } : null}
			/>
		</Dialog>
	);
}
