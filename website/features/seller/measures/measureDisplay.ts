import { type Timestamp, timestampDate } from "@bufbuild/protobuf/wkt";
import {
	MeasureBasis,
	MeasureRequestKind,
	MeasureRequestState,
	MeasureState,
	RevokeReason,
} from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import {
	MeasureKind,
	type MeasureRequest,
	RemediationUnavailableReason,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	commonPolicyCategory,
	moderationMeasureBasis,
	moderationMeasureRequestKindSubmittedNote,
	moderationMeasureRequestStateWithKind,
	moderationMeasureState,
	moderationRevokeReason,
	sellerMeasureAppealDeadline,
	sellerMeasureMetaKind,
	sellerMeasureMetaSeverity,
	sellerMeasureMetaTerminationGround,
	sellerMeasureRejectionCooldownWarning,
	sellerMeasureRequestReplyNote,
	sellerMeasureTerminationEffective,
	sellerMeasureTerminationEffectiveEnded,
	sellerMeasureTerminationNotice,
	sellerMeasureTitleFallback,
	sellerMeasureTitleRisk,
	sellerMeasureTitleRiskFallback,
} from "@hawkr/ui-text/keys";
import type { ChipColor } from "@/components/ui/Chip";
import { formatTaipeiDateTime } from "@/lib/date/taipei";
import { type ErrorRef, errorRef } from "@/lib/errors/coded";
import { optionalText, type UiText } from "@/lib/i18n/ui-text";
import {
	appealBlockedReason,
	remediationBlockedReason,
	type SellerMeasure,
} from "@/lib/seller/measures";

export const MEASURES_PATH = "/seller/measures";

export function measureHref(measure: Pick<SellerMeasure, "id">): string {
	return `${MEASURES_PATH}/${encodeURIComponent(measure.id)}`;
}

export function appealHref(measure: Pick<SellerMeasure, "id">): string {
	return `${measureHref(measure)}/appeal`;
}

export function remediationHref(measure: Pick<SellerMeasure, "id">): string {
	return `${measureHref(measure)}/remediation`;
}

export function measureTitle(
	ut: UiText,
	m: Pick<SellerMeasure, "basis" | "findings" | "riskGround">,
): string {
	switch (m.basis) {
		case MeasureBasis.VIOLATION: {
			const lead = m.findings[0];
			return (
				(lead && optionalText(ut, commonPolicyCategory(lead.category))) ??
				ut(sellerMeasureTitleFallback())
			);
		}
		case MeasureBasis.RISK:
			return ut(
				sellerMeasureTitleRisk({ ground: m.riskGround }) ??
					sellerMeasureTitleRiskFallback(),
			);
		case MeasureBasis.CONTRACT:
			return (
				optionalText(ut, moderationMeasureBasis(MeasureBasis.CONTRACT)) ??
				ut(sellerMeasureTitleFallback())
			);
		default:
			return ut(sellerMeasureTitleFallback());
	}
}

export function measureMeta(
	ut: UiText,
	m: Pick<SellerMeasure, "findings" | "kind"> &
		Partial<Pick<SellerMeasure, "terminationGround">>,
): string | undefined {
	const lead = m.findings[0];
	const severity = lead
		? optionalText(ut, sellerMeasureMetaSeverity({ severity: lead.severity }))
		: undefined;
	const kind = optionalText(ut, sellerMeasureMetaKind({ kind: m.kind }));
	const ground =
		m.kind === MeasureKind.TERMINATION && m.terminationGround !== undefined
			? optionalText(
					ut,
					sellerMeasureMetaTerminationGround({ ground: m.terminationGround }),
				)
			: undefined;
	const parts = [severity, kind, ground].filter((part): part is string =>
		Boolean(part),
	);
	return parts.length > 0 ? parts.join(" · ") : undefined;
}

function formatTimestamp(ts: Timestamp): string {
	return formatTaipeiDateTime(timestampDate(ts));
}

export function measurePeriodText(
	ut: UiText,
	m: Pick<SellerMeasure, "period" | "kind">,
): string | undefined {
	const { period } = m;
	if (!period?.startTime) return undefined;
	const start = formatTimestamp(period.startTime);
	if (m.kind === MeasureKind.TERMINATION) {
		return ut(
			period.endTime
				? sellerMeasureTerminationEffectiveEnded({
						start,
						end: formatTimestamp(period.endTime),
					})
				: sellerMeasureTerminationEffective({ start }),
		);
	}
	if (m.kind === MeasureKind.CONTENT_TAKEDOWN) return undefined;
	if (period.endTime) {
		return `停權期間：${start} 至 ${formatTimestamp(period.endTime)}`;
	}
	return `停權期間：${start} 起，未定結束時間，平台定期複審`;
}

export interface StatusDisplay {
	label: string;
	color: ChipColor;
}

function measureStateColor(state: MeasureState): ChipColor | undefined {
	switch (state) {
		case MeasureState.ISSUED:
		case MeasureState.SCHEDULED:
			return "warning";
		case MeasureState.ACTIVE:
			return "danger";
		case MeasureState.ENDED:
		case MeasureState.REVOKED:
			return "default";
		default:
			return undefined;
	}
}

function pendingRequest(
	m: Pick<SellerMeasure, "requests">,
): MeasureRequest | undefined {
	return m.requests.find((r) => r.state === MeasureRequestState.PENDING);
}

function latestDecidedRequest(
	m: Pick<SellerMeasure, "requests">,
): MeasureRequest | undefined {
	return m.requests.find(
		(r) =>
			r.state === MeasureRequestState.ACCEPTED ||
			r.state === MeasureRequestState.REJECTED,
	);
}

export function remediationEntry(
	m: Pick<
		SellerMeasure,
		"canRequestRemediation" | "remediationUnavailabilities"
	>,
): { enabled: boolean; reason?: string } | undefined {
	if (m.canRequestRemediation) return { enabled: true };
	switch (m.remediationUnavailabilities[0]?.reason) {
		case RemediationUnavailableReason.REMEDIATION_PENDING:
		case RemediationUnavailableReason.APPEAL_PENDING:
		case RemediationUnavailableReason.COOLDOWN:
			return { enabled: false, reason: remediationBlockedReason(m) };
		default:
			return undefined;
	}
}

function requestStatusDisplay(
	ut: UiText,
	request: MeasureRequest,
): StatusDisplay | undefined {
	const label = optionalText(
		ut,
		moderationMeasureRequestStateWithKind(request.state, {
			kind: request.kind,
		}),
	);
	if (label === undefined) return undefined;
	switch (request.state) {
		case MeasureRequestState.PENDING:
			return { label, color: "warning" };
		case MeasureRequestState.ACCEPTED:
			return { label, color: "success" };
		case MeasureRequestState.REJECTED:
			return { label, color: "danger" };
		default:
			return undefined;
	}
}

export function measureStatusDisplay(
	ut: UiText,
	m: Pick<SellerMeasure, "requests" | "state" | "kind">,
): StatusDisplay | undefined {
	const pending = pendingRequest(m);
	if (pending) return requestStatusDisplay(ut, pending);
	const decided = latestDecidedRequest(m);
	if (decided) {
		const display = requestStatusDisplay(ut, decided);
		if (display) return display;
	}
	return measureStateDisplay(ut, m);
}

function measureStateDisplay(
	ut: UiText,
	m: Pick<SellerMeasure, "state" | "kind">,
): StatusDisplay | undefined {
	const color = measureStateColor(m.state);
	const label = optionalText(
		ut,
		moderationMeasureState(m.state, { kind: m.kind }),
	);
	return color && label ? { label, color } : undefined;
}

export function measureStatusChips(
	ut: UiText,
	m: Pick<SellerMeasure, "requests" | "state" | "kind">,
): StatusDisplay[] {
	const pending = pendingRequest(m);
	if (!pending) {
		const single = measureStatusDisplay(ut, m);
		return single ? [single] : [];
	}
	const state = measureStateDisplay(ut, m);
	const request = measureStatusDisplay(ut, m);
	return [state, request].filter((c): c is StatusDisplay => c !== undefined);
}

export function requestNote(
	ut: UiText,
	m: Pick<SellerMeasure, "requests">,
): string | undefined {
	const pending = pendingRequest(m);
	if (pending) {
		return optionalText(
			ut,
			moderationMeasureRequestKindSubmittedNote(pending.kind),
		);
	}
	const decided = latestDecidedRequest(m);
	return decided?.decisionReason
		? ut(sellerMeasureRequestReplyNote({ reason: decided.decisionReason }))
		: undefined;
}

function isRevokeNoteReason(reason: RevokeReason): boolean {
	return reason === RevokeReason.CASCADED;
}

export function revokeNote(
	ut: UiText,
	m: Pick<SellerMeasure, "revokeReason" | "state">,
): string | undefined {
	return m.state === MeasureState.REVOKED && isRevokeNoteReason(m.revokeReason)
		? optionalText(ut, moderationRevokeReason(m.revokeReason))
		: undefined;
}

export function terminationNoticeText(
	ut: UiText,
	m: Pick<SellerMeasure, "kind" | "state" | "period">,
): string | undefined {
	if (m.kind !== MeasureKind.TERMINATION) return undefined;
	if (m.state !== MeasureState.SCHEDULED) return undefined;
	const start = m.period?.startTime;
	if (!start) return undefined;
	return ut(sellerMeasureTerminationNotice({ start: formatTimestamp(start) }));
}

export function appealEntry(
	ut: UiText,
	m: Pick<
		SellerMeasure,
		"canAppeal" | "appealUnavailabilities" | "state" | "appealDeadlineTime"
	>,
): { enabled: boolean; reason?: string; deadline?: string } {
	const deadline =
		m.state !== MeasureState.REVOKED && m.appealDeadlineTime
			? ut(
					sellerMeasureAppealDeadline({
						deadline: formatTimestamp(m.appealDeadlineTime),
					}),
				)
			: undefined;
	return m.canAppeal
		? { enabled: true, deadline }
		: { enabled: false, reason: appealBlockedReason(m), deadline };
}

const SECONDS_PER_DAY = 86400;

export function rejectionCooldownWarning(
	ut: UiText,
	measure: Pick<SellerMeasure, "rejectionCooldown">,
): string | undefined {
	const cooldown = measure.rejectionCooldown;
	if (!cooldown) return undefined;
	const seconds = Number(cooldown.seconds) + cooldown.nanos / 1e9;
	const days = Math.max(1, Math.ceil(seconds / SECONDS_PER_DAY));
	return ut(sellerMeasureRejectionCooldownWarning({ days }));
}

export const MEASURE_LOAD_FAILED_TITLE: ErrorRef =
	errorRef("measure.loadFailed");
export const MEASURE_LOAD_FAILED_DESCRIPTION: ErrorRef = errorRef(
	"measure.loadFailedHint",
);
export const MEASURE_NOT_FOUND_TITLE: ErrorRef = errorRef("measure.notFound");
export const MEASURE_NOT_FOUND_DESCRIPTION: ErrorRef = errorRef(
	"measure.notFoundHint",
);
export const MEASURE_NOT_FOUND_ACTION = "回到措施與申覆";
