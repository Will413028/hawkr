import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { ContentKind } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { describe, expect, it } from "vitest";
import {
	allStoreGovernanceCategories,
	assessableFor,
	communityAssessableCategories,
	reporterSelectableFor,
} from "../src/policy-applicability.gen";

const COMMUNITY = [
	PolicyCategory.SPAM,
	PolicyCategory.HARASSMENT,
	PolicyCategory.HATE,
	PolicyCategory.SEXUAL_CONTENT,
];

describe("reporter selectable categories", () => {
	it("community reports take the applicable categories plus OTHER, never PLATFORM_ABUSE", () => {
		for (const kind of [ContentKind.REVIEW, ContentKind.CHAT_MESSAGE]) {
			expect(reporterSelectableFor(kind)).toEqual([
				...assessableFor(kind).filter(
					(c) => c !== PolicyCategory.PLATFORM_ABUSE,
				),
				PolicyCategory.OTHER,
			]);
			for (const c of COMMUNITY) {
				expect(reporterSelectableFor(kind)).toContain(c);
			}
		}
		expect(reporterSelectableFor(ContentKind.UNSPECIFIED)).toEqual([]);
	});
});

describe("policy category applicability constants", () => {
	it("generate the community and filter sets", () => {
		expect(assessableFor(ContentKind.STORE)).toHaveLength(16);
		expect(assessableFor(ContentKind.STORE)).not.toContain(
			PolicyCategory.OTHER,
		);
		for (const c of COMMUNITY) {
			expect(assessableFor(ContentKind.STORE)).toContain(c);
		}
		expect(communityAssessableCategories).toHaveLength(11);
		expect(allStoreGovernanceCategories).toHaveLength(17);
		expect(allStoreGovernanceCategories).toContain(PolicyCategory.OTHER);
	});

	it("returns categories for each content kind", () => {
		expect(assessableFor(ContentKind.PRODUCT)).toEqual([
			PolicyCategory.FOOD_SAFETY,
			PolicyCategory.PROHIBITED_GOODS,
			PolicyCategory.UNLICENSED_SALE,
			PolicyCategory.MISLEADING_INFO,
			PolicyCategory.FAKE_CERTIFICATION,
			PolicyCategory.COUNTERFEIT,
			PolicyCategory.IP_INFRINGEMENT,
			PolicyCategory.FRAUD,
			PolicyCategory.OFF_PLATFORM_TRADE,
			PolicyCategory.IMPERSONATION,
			PolicyCategory.HATE,
			PolicyCategory.SEXUAL_CONTENT,
		]);
		expect(assessableFor(ContentKind.POST)).toEqual(
			communityAssessableCategories,
		);
		for (const kind of [
			ContentKind.COMMENT,
			ContentKind.FORUM_ENTRY,
			ContentKind.CHAT_MESSAGE,
			ContentKind.REVIEW_REPLY,
		]) {
			expect(assessableFor(kind)).toEqual(communityAssessableCategories);
		}
		expect(assessableFor(ContentKind.UNSPECIFIED)).toEqual([]);
	});
});
