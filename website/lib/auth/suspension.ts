import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { commonPolicyCategory } from "@hawkr/ui-text/keys";
import { formatTaipeiDate } from "@/lib/date/taipei";
import { optionalText, type UiText } from "@/lib/i18n/ui-text";
import type { IdentitySuspension } from "./storage";

export function suspensionCategoryText(
	ut: UiText,
	suspension: IdentitySuspension,
): string | undefined {
	if (suspension.category === PolicyCategory.UNSPECIFIED) return undefined;
	return optionalText(ut, commonPolicyCategory(suspension.category));
}

export function suspensionReasonText(
	suspension: IdentitySuspension,
): string | undefined {
	const reason = suspension.reason.trim();
	return reason === "" ? undefined : reason;
}

export function suspensionDateText(
	suspension: IdentitySuspension,
): string | undefined {
	if (!suspension.suspendedAt) return undefined;
	return formatTaipeiDate(suspension.suspendedAt) || undefined;
}
