import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { SubjectKind } from "@hawkr/api/gen/hawkr/common/v1alpha1/subject_kind_pb";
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
		for (const kind of [SubjectKind.REVIEW, SubjectKind.CHAT_MESSAGE]) {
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
		expect(reporterSelectableFor(SubjectKind.UNSPECIFIED)).toEqual([]);
	});
});

describe("policy category applicability constants", () => {
	it("generate the community and filter sets", () => {
		expect(assessableFor(SubjectKind.STORE)).toHaveLength(16);
		expect(assessableFor(SubjectKind.STORE)).not.toContain(
			PolicyCategory.OTHER,
		);
		for (const c of COMMUNITY) {
			expect(assessableFor(SubjectKind.STORE)).toContain(c);
		}
		expect(communityAssessableCategories).toHaveLength(11);
		expect(allStoreGovernanceCategories).toHaveLength(17);
		expect(allStoreGovernanceCategories).toContain(PolicyCategory.OTHER);
	});

	it("returns categories for each content kind", () => {
		expect(assessableFor(SubjectKind.PRODUCT)).toEqual([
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
		expect(assessableFor(SubjectKind.POST)).toEqual(
			communityAssessableCategories,
		);
		for (const kind of [
			SubjectKind.COMMENT,
			SubjectKind.FORUM_ENTRY,
			SubjectKind.CHAT_MESSAGE,
			SubjectKind.REVIEW_REPLY,
		]) {
			expect(assessableFor(kind)).toEqual(communityAssessableCategories);
		}
		expect(assessableFor(SubjectKind.UNSPECIFIED)).toEqual([]);
	});
});
