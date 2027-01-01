"use client";

import { timestampDate } from "@bufbuild/protobuf/wkt";
import {
	type Measure,
	ViolationStatus,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import { SubjectKind } from "@hawkr/api/gen/hawkr/common/v1alpha1/subject_kind_pb";
import { ContentSnapshotState } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { commonSubjectKind } from "@hawkr/ui-text/keys";
import Link from "next/link";
import { MeasureActorName } from "@/components/reference/MeasureActor";
import {
	BuyerReference,
	StoreReference,
} from "@/components/reference/Reference";
import { DeadlineLine, StatusBadge } from "@/components/UI";
import { formatDateTimeShort } from "@/lib/format";
import { policyCategoryText } from "@/lib/policy-category";
import { staffTextOrUnknown } from "@/lib/ui-text";
import { Field, Section } from "../../governance/DetailBits";
import { EvidenceImages } from "../../governance/EvidenceImages";
import {
	endTimeText,
	measureBasisText,
	measureStateBadge,
	revokeDetailText,
	revokeReasonLabel,
	violationSeverityText,
} from "../../merchants/[id]/measure";
import {
	canBeUntilLifted,
	evidenceLinks,
	revisionComparison,
	submittedVersionText,
} from "../measure-actions";
import {
	pendingRequestOf,
	requestKindLabel,
	requestStateText,
} from "../measure-inbox";

function timeText(value: Parameters<typeof timestampDate>[0] | undefined) {
	return value ? formatDateTimeShort(timestampDate(value)) : "-";
}

function statementLabel(measure: Measure): string {
	return measure.buyerId ? "給買家的理由" : "給賣家的理由";
}

function openEndText(measure: Measure): string {
	return canBeUntilLifted(measure) ? "直到解除" : "-";
}

function EvidenceList({
	evidence,
}: {
	evidence: Parameters<typeof evidenceLinks>[0];
}) {
	const links = evidenceLinks(evidence);
	if (links.length === 0) return <>-</>;
	return (
		<ul style={{ listStyle: "none", padding: 0, margin: 0 }}>
			{links.map((link) => (
				<li key={link.label}>
					{link.href ? (
						<a href={link.href} target="_blank" rel="noopener noreferrer">
							{link.label}
						</a>
					) : (
						link.label
					)}
				</li>
			))}
		</ul>
	);
}

function ContentImagesLabel({ kind, id }: { kind: SubjectKind; id: string }) {
	const text = staffTextOrUnknown(commonSubjectKind(kind));
	return (
		<>
			{text}{" "}
			{kind === SubjectKind.STORE ? (
				<StoreReference id={id} />
			) : kind === SubjectKind.BUYER ? (
				<BuyerReference id={id} />
			) : (
				id
			)}{" "}
			的圖片
		</>
	);
}

export function PendingRequestSection({
	measure,
	now,
}: {
	measure: Measure;
	now: Date;
}) {
	const request = pendingRequestOf(measure);
	if (!request) return null;
	const comparison = revisionComparison(measure, request.revision);
	return (
		<Section
			id="measure-pending-request-title"
			icon="quiz"
			title="待處理的請求"
		>
			<div className="info-grid">
				<Field label="請求">{requestKindLabel(request.kind)}</Field>
				<Field label="提出時間">{timeText(request.submitTime)}</Field>
				<Field label="理由" fullWidth>
					<span style={{ whiteSpace: "pre-wrap" }}>
						{request.reason || "-"}
					</span>
				</Field>
				<Field label="佐證" fullWidth>
					<EvidenceList evidence={request.evidence} />
				</Field>
			</div>
			<p>
				<DeadlineLine
					label="裁定期限"
					deadline={request.decideDeadline}
					now={now}
				/>
			</p>
			<p>
				{submittedVersionText(
					request.revision,
					measure.currentRevision,
					measure.buyerId ? "買家" : "賣家",
				)}
			</p>
			{comparison && (
				<div style={{ overflowX: "auto" }}>
					<table className="tab-table">
						<thead>
							<tr>
								<th></th>
								<th>第 {comparison.submitted.revision} 版</th>
								<th>第 {comparison.current.revision} 版</th>
							</tr>
						</thead>
						<tbody>
							<tr>
								<th scope="row">{statementLabel(measure)}</th>
								<td style={{ whiteSpace: "pre-wrap" }}>
									{comparison.submitted.statement || "-"}
								</td>
								<td style={{ whiteSpace: "pre-wrap" }}>
									{comparison.current.statement || "-"}
								</td>
							</tr>
							<tr>
								<th scope="row">結束時間</th>
								<td>
									{comparison.submitted.endTime
										? formatDateTimeShort(comparison.submitted.endTime)
										: openEndText(measure)}
								</td>
								<td>
									{comparison.current.endTime
										? formatDateTimeShort(comparison.current.endTime)
										: openEndText(measure)}
								</td>
							</tr>
						</tbody>
					</table>
				</div>
			)}
		</Section>
	);
}

export function MeasureContentSection({ measure }: { measure: Measure }) {
	const state = measureStateBadge(measure.state, measure.kind);
	const revoked = revokeDetailText(measure);
	const pastRequests = measure.requests.filter(
		(r) => r !== pendingRequestOf(measure),
	);
	return (
		<Section id="measure-content-title" icon="list_alt" title="措施內容">
			<div className="info-grid">
				<Field label="依據">{measureBasisText(measure)}</Field>
				<Field label="狀態">
					<StatusBadge variant={state.variant}>{state.label}</StatusBadge>
					{revoked && `（撤銷：${revoked}）`}
					{revoked && (
						<>
							・
							<MeasureActorName actor={measure.revokedBy} />
						</>
					)}
				</Field>
				<Field label={statementLabel(measure)} fullWidth>
					<span style={{ whiteSpace: "pre-wrap" }}>
						{measure.statement || "-"}
					</span>
				</Field>
				<Field label="建立時間">
					{timeText(measure.createTime)}
					{" · "}
					<MeasureActorName actor={measure.creator} />
				</Field>
				{measure.period?.startTime && (
					<Field label="生效時間">{timeText(measure.period.startTime)}</Field>
				)}
				{(endTimeText(measure) || canBeUntilLifted(measure)) && (
					<Field label="結束時間">{endTimeText(measure) ?? "直到解除"}</Field>
				)}
				{measure.reviewBy && (
					<Field label="複審期限">{timeText(measure.reviewBy)}</Field>
				)}
				{measure.appealDeadlineTime && (
					<Field label="申覆期限">{timeText(measure.appealDeadlineTime)}</Field>
				)}
				{measure.sourceMeasureId && (
					<Field label="來源措施">
						<Link href={`/admin/measures/${measure.sourceMeasureId}`}>
							{measure.sourceMeasureId}
						</Link>
					</Field>
				)}
				{measure.contents.map((ref) => (
					<Field
						key={`${ref.kind}-${ref.id}`}
						label={<ContentImagesLabel kind={ref.kind} id={ref.id} />}
						fullWidth
					>
						{ref.snapshotState === ContentSnapshotState.CAPTURED ? (
							<EvidenceImages
								images={
									measure.contentBodies.find(
										(body) => body.kind === ref.kind && body.id === ref.id,
									)?.images ?? []
								}
							/>
						) : (
							"快照已清除"
						)}
					</Field>
				))}
				{pastRequests.length > 0 && (
					<Field label="請求" fullWidth>
						<ul style={{ listStyle: "none", padding: 0, margin: 0 }}>
							{pastRequests.map((request) => (
								<li key={request.id}>
									{requestStateText(request)}・{timeText(request.submitTime)}
									{request.decisionReason && `・${request.decisionReason}`}
								</li>
							))}
						</ul>
					</Field>
				)}
			</div>
		</Section>
	);
}

export function CitedFindingsSection({ measure }: { measure: Measure }) {
	if (measure.findings.length === 0) return null;
	return (
		<Section id="measure-findings-title" icon="gpp_bad" title="依據的認定">
			<div style={{ overflowX: "auto" }}>
				<table className="tab-table">
					<thead>
						<tr>
							<th>認定</th>
							<th>案件</th>
							<th>類別</th>
							<th>嚴重度</th>
							<th>建立時間</th>
							<th>狀態</th>
							<th>來源措施</th>
						</tr>
					</thead>
					<tbody>
						{measure.findings.map((finding) => (
							<tr key={finding.id}>
								<td>{finding.id}</td>
								<td>
									{finding.caseId ? (
										<Link href={`/admin/moderation/cases/${finding.caseId}`}>
											{finding.caseId}
										</Link>
									) : (
										"-"
									)}
								</td>
								<td>{policyCategoryText(finding.category)}</td>
								<td>{violationSeverityText(finding.severity)}</td>
								<td>{timeText(finding.createTime)}</td>
								<td>
									{finding.status === ViolationStatus.REVOKED ? (
										<StatusBadge variant="gray">
											{`已撤銷：${timeText(finding.revokeTime)}・${revokeReasonLabel(finding.revokeReason)}・`}
											<MeasureActorName
												actor={finding.revokedBy}
												context="table"
											/>
										</StatusBadge>
									) : (
										"-"
									)}
								</td>
								<td>
									{finding.originMeasureId &&
									finding.originMeasureId !== measure.id ? (
										<Link href={`/admin/measures/${finding.originMeasureId}`}>
											{finding.originMeasureId}
										</Link>
									) : (
										"-"
									)}
								</td>
							</tr>
						))}
					</tbody>
				</table>
			</div>
		</Section>
	);
}

export function RevisionsSection({ measure }: { measure: Measure }) {
	if (measure.revisions.length === 0) return null;
	return (
		<Section id="measure-revisions-title" icon="history" title="版本紀錄">
			<div style={{ overflowX: "auto" }}>
				<table className="tab-table">
					<thead>
						<tr>
							<th>版本</th>
							<th>{statementLabel(measure)}</th>
							<th>結束時間</th>
							<th>操作者</th>
							<th>建立時間</th>
						</tr>
					</thead>
					<tbody>
						{measure.revisions.map((revision) => (
							<tr key={revision.revision}>
								<td>第 {revision.revision} 版</td>
								<td style={{ whiteSpace: "pre-wrap" }}>
									{revision.statement || "-"}
								</td>
								<td>
									{revision.endTime
										? timeText(revision.endTime)
										: openEndText(measure)}
								</td>
								<td>
									<MeasureActorName
										actor={revision.author}
										context="revision"
									/>
								</td>
								<td>{timeText(revision.createTime)}</td>
							</tr>
						))}
					</tbody>
				</table>
			</div>
		</Section>
	);
}
