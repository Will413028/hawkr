"use client";

import type {
	CaseReport,
	CaseReportSubmission,
	ReportedContentSnapshot,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import { Section } from "@/app/admin/governance/DetailBits";
import { ActorTime } from "@/components/reference/ActorTime";
import { Button, StatusBadge } from "@/components/UI";
import { documentSrc } from "@/lib/document-src";
import { connectErrorText } from "@/lib/error-text";
import { EMPTY_PAGE_TEXT } from "@/lib/keyset-pages";
import { policyCategoryText } from "@/lib/policy-category";
import { reportMarkText } from "../../case-actions";
import { reportAnchorId } from "../../case-list";
import { timeText } from "../../case-snapshot";
import { reportOutcomeText, submissionName } from "../../moderation-text";
import { ReporterName } from "../../ReporterName";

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
	count,
	loading,
	error,
	onRetry,
	page,
	nextPageToken,
	onPrevious,
	onNext,
	snapshots,
	onMark,
}: {
	reports: readonly CaseReport[];
	count: number;
	loading: boolean;
	error: unknown;
	onRetry: () => void;
	page: number;
	nextPageToken: string;
	onPrevious: () => void;
	onNext: () => void;
	snapshots: readonly ReportedContentSnapshot[];
	onMark: (reportId: string) => void;
}) {
	return (
		<Section
			id="moderation-case-reports"
			icon="flag"
			title={`檢舉（${count}）`}
		>
			{loading ? (
				<p role="status">載入檢舉中...</p>
			) : error ? (
				<div className="adm-operation-error" role="alert">
					<MaterialSymbol name="error" />
					<div>{connectErrorText(error, "檢舉讀取失敗")}</div>
					<Button variant="outline" onClick={onRetry}>
						重試
					</Button>
				</div>
			) : reports.length === 0 ? (
				<p>{page > 1 ? EMPTY_PAGE_TEXT : "沒有檢舉。"}</p>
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
									{timeText(report.createTime)}・
									<ReporterName report={report} />・
									{reportOutcomeText(report.outcome)}
								</div>
								{report.mark !== undefined && (
									<div>
										<StatusBadge variant="gray">
											{reportMarkText(report.mark)}
										</StatusBadge>
										{" 標記 "}
										<ActorTime
											adminId={report.markedByAdminId}
											time={timeText(report.markTime)}
										/>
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
			{(page > 1 || nextPageToken) && (
				<div style={{ display: "flex", gap: 8, justifyContent: "flex-end" }}>
					<Button variant="outline" disabled={page <= 1} onClick={onPrevious}>
						上一頁
					</Button>
					<Button variant="outline" disabled={!nextPageToken} onClick={onNext}>
						下一頁
					</Button>
				</div>
			)}
		</Section>
	);
}
