import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { ContentKind } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { describe, expect, it } from "vitest";
import {
	MODERATION_SUBMIT_REPORT_REQUEST_CATEGORY,
	SELLER_CREATE_REPORT_REQUEST_CATEGORY,
} from "../src/accepted.gen";
import {
	allStoreGovernanceCategories,
	assessableFor,
	communityAssessableCategories,
	storeAssessableCategories,
} from "../src/policy-applicability.gen";

const COMMUNITY = [
	PolicyCategory.SPAM,
	PolicyCategory.HARASSMENT,
	PolicyCategory.HATE,
	PolicyCategory.SEXUAL_CONTENT,
];

describe("accepted_policy_categories constants", () => {
	it("never contain UNSPECIFIED or duplicates", () => {
		for (const list of [
			SELLER_CREATE_REPORT_REQUEST_CATEGORY,
			MODERATION_SUBMIT_REPORT_REQUEST_CATEGORY,
		]) {
			expect(list).not.toContain(PolicyCategory.UNSPECIFIED);
			expect(new Set(list).size).toBe(list.length);
		}
	});

	it("store reports take 12 values and none of the 4 community categories", () => {
		expect(SELLER_CREATE_REPORT_REQUEST_CATEGORY).toHaveLength(12);
		for (const c of [...COMMUNITY, PolicyCategory.PLATFORM_ABUSE]) {
			expect(SELLER_CREATE_REPORT_REQUEST_CATEGORY).not.toContain(c);
		}
	});

	it("community reports take 8 values, the 4 community categories included", () => {
		expect(MODERATION_SUBMIT_REPORT_REQUEST_CATEGORY).toHaveLength(8);
		for (const c of COMMUNITY) {
			expect(MODERATION_SUBMIT_REPORT_REQUEST_CATEGORY).toContain(c);
		}
	});
});

describe("policy category applicability constants", () => {
	it("generate the store, community, and filter sets", () => {
		expect(storeAssessableCategories).toHaveLength(12);
		expect(storeAssessableCategories).not.toContain(PolicyCategory.OTHER);
		expect(storeAssessableCategories).not.toContain(PolicyCategory.SPAM);
		expect(storeAssessableCategories).not.toContain(PolicyCategory.HARASSMENT);
		expect(storeAssessableCategories).not.toContain(PolicyCategory.HATE);
		expect(storeAssessableCategories).not.toContain(
			PolicyCategory.SEXUAL_CONTENT,
		);
		expect(communityAssessableCategories).toHaveLength(11);
		expect(allStoreGovernanceCategories).toHaveLength(13);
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
