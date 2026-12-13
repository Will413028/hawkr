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
	delegationAuditResultPendingNotice,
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
import type { DelegatedOperationState } from "./model";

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
	"備貨、出貨與物流狀態",
	"取消、退款與售後決策",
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

export function delegatedOperationStateCopy(state: DelegatedOperationState): {
	label: string;
	title: string;
	description: string;
} {
	switch (state) {
		case "active":
			return {
				label: "ADM 代行中",
				title: "代行工作區",
				description: "工作階段有效，所有動作會記錄在目前的 ADM 身分下。",
			};
		case "expiring":
			return {
				label: "代行即將到期",
				title: "工作階段即將到期",
				description: "請先完成並儲存目前工作；到期後會立即停止所有代行操作。",
			};
		case "expired":
			return {
				label: "代行已到期",
				title: "代行工作階段已到期",
				description:
					"已停止所有代行操作。請返回賣家資料後重新確認資格，再建立新的工作階段。",
			};
		case "revoked":
			return {
				label: "代行已撤銷",
				title: "代行權限已被撤銷",
				description:
					"伺服器已撤銷此工作階段，所有代行操作都已停止。請返回賣家資料確認原因。",
			};
		case "end_unknown":
			return {
				label: "結束結果待確認",
				title: "工作階段結束結果尚未確認",
				description:
					"為避免在狀態不明時繼續操作，已停止所有代行寫入。請重試結束，或返回賣家資料。",
			};
		case "target_mismatch":
			return {
				label: "目標不相符",
				title: "工作階段與目前店家不相符",
				description:
					"為避免操作錯誤店家，已停止所有代行操作。請返回賣家列表重新選擇目標。",
			};
		default:
			return {
				label: "代行不可用",
				title: "目前無法確認代行工作階段",
				description:
					"工作階段資料不完整或服務暫時無法使用，已停止所有代行操作。請稍後重試。",
			};
	}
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

export function auditPendingNoticeText(value: AuditResult): string | undefined {
	return staffTextOrUndefined(delegationAuditResultPendingNotice(value));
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
