import type {
	AuditOrigin,
	AuthorizationAction,
	AuthorizationSource,
	GrantOutcome,
	PreflightDenial,
} from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import type {
	AuditAction,
	AuditResourceType,
	AuditResult,
	Capability,
	DelegationReason,
	DelegationStatus,
	RiskLevel,
} from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import {
	adminDelegationAuditOrigin,
	adminDelegationAuthorizationAction,
	adminDelegationAuthorizationSource,
	adminDelegationAuthorizationSourceReferenceHint,
	adminDelegationGrantOutcome,
	adminDelegationGrantOutcomeSavedNotice,
	adminDelegationPreflightDenial,
	delegationAuditAction,
	delegationAuditResourceType,
	delegationAuditResult,
	delegationAuditResultDiffSummaryEmpty,
	delegationAuditResultNoDiffNotice,
	delegationCapability,
	delegationDelegationReason,
	delegationDelegationStatus,
	delegationDelegationStatusDurationUnknown,
	delegationDelegationStatusOpenEndText,
	delegationRiskLevel,
	delegationRiskLevelOperationBadge,
} from "@hawkr/ui-text/keys";
import { formatStaff } from "@hawkr/ui-text/zh-TW";
import { staffTextOrUnknown } from "@/lib/ui-text";

export function capabilityText(value: Capability): string {
	return staffTextOrUnknown(delegationCapability(value));
}

export function capabilityListText(values: readonly Capability[]): string {
	return values.map(capabilityText).join("、") || "—";
}

export function auditActionText(value: AuditAction): string {
	return staffTextOrUnknown(delegationAuditAction(value));
}

export function auditResultText(value: AuditResult): string {
	return staffTextOrUnknown(delegationAuditResult(value));
}

export function auditResourceTypeText(value: AuditResourceType): string {
	return staffTextOrUnknown(delegationAuditResourceType(value));
}

export function riskLevelText(value: RiskLevel): string {
	return staffTextOrUnknown(delegationRiskLevel(value));
}

export function sessionStatusText(value: DelegationStatus): string {
	return staffTextOrUnknown(delegationDelegationStatus(value));
}

export function reasonText(value: DelegationReason): string {
	return staffTextOrUnknown(delegationDelegationReason(value));
}

export function authorizationSourceText(value: AuthorizationSource): string {
	return staffTextOrUnknown(adminDelegationAuthorizationSource(value));
}

export function authorizationActionText(value: AuthorizationAction): string {
	return staffTextOrUnknown(adminDelegationAuthorizationAction(value));
}

export function auditOriginText(value: AuditOrigin): string {
	return staffTextOrUnknown(adminDelegationAuditOrigin(value));
}

export function grantOutcomeText(value: GrantOutcome): string {
	return staffTextOrUnknown(adminDelegationGrantOutcome(value));
}

export function preflightDenialText(value: PreflightDenial): string {
	return staffTextOrUnknown(adminDelegationPreflightDenial(value));
}

export const DELEGATED_OPERATION_PROHIBITED_LABELS = [
	"退貨與未收到等售後案件的決定",
	"付款、結算、銀行與財務資料",
	"身分、認證、密碼與帳號安全",
] as const;

export function delegatedAuditResourceDisplay(entry: {
	resourceName: string;
	resourceId: string;
}): string {
	if (entry.resourceName) return entry.resourceName;
	if (entry.resourceId) return `#${entry.resourceId}`;
	return "—";
}

function staffTextOrUndefined(
	message: Parameters<typeof formatStaff>[0] | undefined,
): string | undefined {
	return message === undefined ? undefined : formatStaff(message);
}

export function auditNoDiffNoticeText(value: AuditResult): string {
	return staffTextOrUnknown(delegationAuditResultNoDiffNotice(value));
}

export function auditDiffSummaryEmptyText(value: AuditResult): string {
	return staffTextOrUnknown(delegationAuditResultDiffSummaryEmpty(value));
}

export function riskBadgeText(value: RiskLevel): string | undefined {
	return staffTextOrUndefined(delegationRiskLevelOperationBadge(value));
}

export function sessionOpenEndText(
	value: DelegationStatus,
): string | undefined {
	return staffTextOrUndefined(delegationDelegationStatusOpenEndText(value));
}

export function sessionDurationUnknownText(
	value: DelegationStatus,
): string | undefined {
	return staffTextOrUndefined(delegationDelegationStatusDurationUnknown(value));
}

export function grantSavedText(value: GrantOutcome): string {
	return staffTextOrUnknown(adminDelegationGrantOutcomeSavedNotice(value));
}

export function authorizationSourceHint(value: AuthorizationSource): string {
	return staffTextOrUnknown(
		adminDelegationAuthorizationSourceReferenceHint(value),
	);
}
