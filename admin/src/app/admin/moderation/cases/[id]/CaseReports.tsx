"use client";

import type {
	CaseReport,
	CaseReportSubmission,
	ReportedContentSnapshot,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { Section } from "@/app/admin/governance/DetailBits";
import { documentSrc } from "@/app/admin/merchants/[id]/kyc-application";
import { Button, StatusBadge } from "@/components/UI";
import { policyCategoryText } from "@/lib/policy-category";
import { reportMarkText } from "../../case-actions";
import { reportAnchorId } from "../../case-list";
import { actorTimeText, timeText } from "../../case-snapshot";
import {
	reporterText,
	reportOutcomeText,
	submissionName,
} from "../../moderation-text";

function Submission({
	submission,
	snapshots,
}: {
	submission: CaseReportSubmission;
	snapshots: readonly ReportedContentSnapshot[];
}) {
	const snapshot = snapshots.findIndex((s) => s.id === submission.snapshotId);
	return (
		<div>
			<div>
				{submissionName(submission.seq)}・{timeText(submission.createTime)}・
				{policyCategoryText(submission.category)}
				{submission.orderNo && `・訂單 ${submission.orderNo}`}
				{snapshot >= 0 && `・快照 ${snapshot + 1}`}
			</div>
			<div style={{ whiteSpace: "pre-wrap" }}>
				{submission.description || "（沒有說明）"}
			</div>
			{submission.evidence.length > 0 && (
				<div style={{ display: "flex", flexWrap: "wrap", gap: 12 }}>
					{submission.evidence.map((item, i) => {
						const href = documentSrc(item.viewUri);
						const label = `附件 ${i + 1}`;
						return href ? (
							<a
								key={item.position}
								href={href}
								target="_blank"
								rel="noopener noreferrer"
							>
								{label}
							</a>
						) : (
							<span key={item.position}>{label}</span>
						);
					})}
				</div>
			)}
			{submission.clearedEvidenceCount > 0 && (
				<div className="adm-operation-field-note">
					{`有 ${submission.clearedEvidenceCount} 個附件已超過保留期，檔案已清除。`}
				</div>
			)}
		</div>
	);
}

export function CaseReportsSection({
	reports,
	snapshots,
	onMark,
}: {
	reports: readonly CaseReport[];
	snapshots: readonly ReportedContentSnapshot[];
	onMark: (reportId: string) => void;
}) {
	return (
		<Section
			id="moderation-case-reports"
			icon="flag"
			title={`檢舉（${reports.length}）`}
		>
			{reports.length === 0 ? (
				<p>沒有檢舉。</p>
			) : (
				<ul className="adm-operation-list">
					{reports.map((report) => (
						<li
							key={report.id}
							id={reportAnchorId(report.id)}
							data-report-id={report.id}
						>
							<div>
								<div>
									{timeText(report.createTime)}・{reporterText(report)}・
									{reportOutcomeText(report.outcome)}
								</div>
								{report.mark !== undefined && (
									<div>
										<StatusBadge variant="gray">
											{reportMarkText(report.mark)}
										</StatusBadge>
										{` 標記 ${actorTimeText(report.markedByAdminId, report.markTime)}`}
									</div>
								)}
								{report.submissions.map((submission) => (
									<Submission
										key={submission.seq}
										submission={submission}
										snapshots={snapshots}
									/>
								))}
							</div>
							{report.canMark && (
								<Button variant="outline" onClick={() => onMark(report.id)}>
									標記
								</Button>
							)}
						</li>
					))}
				</ul>
			)}
		</Section>
	);
}
