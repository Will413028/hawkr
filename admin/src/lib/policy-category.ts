import type { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import type { ContentKind } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { commonPolicyCategory } from "@hawkr/ui-text/keys";
import {
	allStoreGovernanceCategories,
	assessableFor,
	communityAssessableCategories,
	storeAssessableCategories,
} from "@hawkr/ui-text/policy-applicability";
import { staffTextOrUnknown } from "@/lib/ui-text";

export const STORE_ASSESSABLE_CATEGORIES = storeAssessableCategories;
export const COMMUNITY_ASSESSABLE_CATEGORIES = communityAssessableCategories;
export const ALL_CATEGORIES = allStoreGovernanceCategories;

export function categoriesForContentKinds(
	kinds: readonly ContentKind[],
): readonly PolicyCategory[] {
	const [first, ...rest] = kinds;
	if (first === undefined) return [];
	return assessableFor(first).filter((category) =>
		rest.every((kind) => assessableFor(kind).includes(category)),
	);
}

export function policyCategoryText(category: PolicyCategory): string {
	return staffTextOrUnknown(commonPolicyCategory(category));
}
