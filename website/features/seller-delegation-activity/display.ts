import { SellerDelegationState } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_app_pb";
import {
	delegationAuditAction,
	delegationAuditResourceType,
	delegationAuditResult,
	delegationDelegationReasonSellerView,
	delegationSellerDelegationState,
} from "@hawkr/ui-text/keys";
import {
	formatTaipeiIsoDate,
	formatTaipeiMonthDayTime,
	formatTaipeiTime,
} from "@/lib/date/taipei";
import { optionalText, type UiText } from "@/lib/i18n/ui-text";

export type ActivityT = (
	key:
		| "periodActive"
		| "periodRange"
		| "counts"
		| "reason"
		| "caseReference"
		| "staffName",
	values: Record<string, string | number>,
) => string;

import type { DelegationActionView, DelegationSessionView } from "./repo";

type SessionChipColor = "warning" | "default" | "danger";

export function stateChipColor(
	session: DelegationSessionView,
): SessionChipColor {
	switch (session.state) {
		case SellerDelegationState.ACTIVE:
			return "warning";
		case SellerDelegationState.REVOKED:
			return "danger";
		default:
			return "default";
	}
}

export function stateText(ut: UiText, session: DelegationSessionView) {
	return optionalText(ut, delegationSellerDelegationState(session.state));
}

export function reasonText(ut: UiText, session: DelegationSessionView) {
	return optionalText(ut, delegationDelegationReasonSellerView(session.reason));
}

export function periodText(
	t: ActivityT,
	session: DelegationSessionView,
): string {
	const start = formatTaipeiMonthDayTime(session.startedAt);
	if (session.endedAt === undefined) return t("periodActive", { start });
	const sameDay =
		formatTaipeiMonthDayTime(session.endedAt).slice(0, 5) === start.slice(0, 5);
	const end = sameDay
		? formatTaipeiTime(session.endedAt)
		: formatTaipeiMonthDayTime(session.endedAt);
	return t("periodRange", { start, end });
}

export function countsText(
	t: ActivityT,
	session: DelegationSessionView,
): string {
	return t("counts", {
		reads: session.readCount,
		changes: session.changeCount,
		reveals: session.revealCount,
	});
}

export function actionLabel(ut: UiText, action: DelegationActionView): string {
	return optionalText(ut, delegationAuditAction(action.action)) ?? "";
}

export function actionResultText(
	ut: UiText,
	action: DelegationActionView,
): string {
	return optionalText(ut, delegationAuditResult(action.result)) ?? "";
}

export function actionResourceText(
	ut: UiText,
	action: DelegationActionView,
): string {
	const type =
		optionalText(ut, delegationAuditResourceType(action.resourceType)) ?? "";
	const id = action.resourceId;
	return [type, id, action.resourceName]
		.filter((part) => part !== "")
		.join(" ");
}

export function actionTimeText(
	action: DelegationActionView,
	sessionStartedAt: number,
): string {
	return formatTaipeiIsoDate(action.at) ===
		formatTaipeiIsoDate(sessionStartedAt)
		? formatTaipeiTime(action.at)
		: formatTaipeiMonthDayTime(action.at);
}
