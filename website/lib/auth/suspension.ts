import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { commonPolicyCategory } from "@hawkr/ui-text/keys";
import { optionalText, type UiText } from "@/lib/i18n/ui-text";
import type { IdentityEnforcement } from "./storage";

export function suspensionCategoryText(
	ut: UiText,
	state: IdentityEnforcement,
): string | undefined {
	if (state.category === PolicyCategory.UNSPECIFIED) return undefined;
	return optionalText(ut, commonPolicyCategory(state.category));
}

export function suspensionReasonText(
	state: IdentityEnforcement,
): string | undefined {
	const reason = state.reason.trim();
	return reason === "" ? undefined : reason;
}
