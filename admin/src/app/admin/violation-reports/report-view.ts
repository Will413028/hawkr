import { type Timestamp, timestampDate } from "@bufbuild/protobuf/wkt";
import type { Measure } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import type {
	Report,
	ReportMove,
} from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/governance_pb";

import { formatDate as formatCalendarDate } from "@hawkr/api/proto/date";
import { documentSrc } from "@/app/admin/merchants/[id]/kyc-application";
import {
	measureKindLabel,
	measureStateBadge,
} from "@/app/admin/merchants/[id]/measure";
import { formatDateTimeShort } from "@/lib/format";
import { policyCategoryText } from "@/lib/policy-category";

export function timeText(value: Timestamp | undefined): string {
	return value ? formatDateTimeShort(timestampDate(value)) : "-";
}

export function supplementTitle(
	index: number,
	createTime: Timestamp | undefined,
): string {
	return `補充 ${index + 1}・${timeText(createTime)}`;
}

export interface EvidenceItem {
	label: string;

	href: string | undefined;
}

export function evidenceItems(
	report: Pick<Report, "evidence" | "supplements">,
): EvidenceItem[] {
	const owner = new Map<number, { supplement: number; ordinal: number }>();
	report.supplements.forEach((supplement, i) => {
		supplement.evidencePositions.forEach((position, j) => {
			owner.set(position, { supplement: i + 1, ordinal: j + 1 });
		});
	});
	let original = 0;
	return report.evidence.map((evidence) => {
		const from = owner.get(evidence.position);
		const label = from
			? `補充 ${from.supplement} 的佐證 ${from.ordinal}`
			: `佐證 ${++original}`;
		return { label, href: documentSrc(evidence.viewUri) };
	});
}

export function reportSummary(
	report: Pick<Report, "id" | "category" | "createTime">,
): string {
	return `通報 ${report.id}・${policyCategoryText(report.category)}・建立 ${timeText(report.createTime)}`;
}

export function supplementSummary(
	report: Pick<Report, "supplementCount" | "latestSupplementTime">,
): string | undefined {
	if (report.supplementCount <= 0) return undefined;
	return `補充 ${report.supplementCount} 則・最新 ${timeText(report.latestSupplementTime)}`;
}

export function moveRecordText(move: ReportMove, caseId: string): string {
	const when = timeText(move.moveTime);
	return move.toCaseId === caseId
		? `通報 ${move.reportId} 於 ${when} 從案件 ${move.fromCaseId} 移入（${move.movedByAdminId}）`
		: `通報 ${move.reportId} 於 ${when} 移到案件 ${move.toCaseId}（${move.movedByAdminId}）`;
}

export function calendarDateText(
	date: { year: number; month: number; day: number } | undefined,
): string {
	const iso = formatCalendarDate(date);
	return iso === "" ? "-" : iso.replaceAll("-", "/");
}

export function derivedMeasureText(
	measure: Pick<Measure, "id" | "kind" | "state">,
): string {
	return `${measureKindLabel(measure.kind)}・${measureStateBadge(measure.state, measure.kind).label}・措施 ${measure.id}`;
}

export function actorTimeText(
	adminId: string,
	time: Timestamp | undefined,
): string {
	if (!adminId && !time) return "-";
	return `${adminId || "-"}・${timeText(time)}`;
}
