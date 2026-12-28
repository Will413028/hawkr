import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { SubjectKind } from "@hawkr/api/gen/hawkr/common/v1alpha1/subject_kind_pb";
import { reporterSelectableFor } from "@hawkr/ui-text/policy-applicability";
import { describe, expect, it } from "vitest";
import { uiTextFor } from "@/lib/i18n/ui-text";
import {
	DESCRIPTION_MAX,
	reportCategoryOptions,
	validateReportDraft,
} from "./report-logic";

describe("reportCategoryOptions", () => {
	const values = (kind: SubjectKind) =>
		reportCategoryOptions(uiTextFor("zh-TW"), kind).map((o) => o.value);

	it("is the server's reporter-selectable set of the target's content kind", () => {
		expect(values(SubjectKind.PRODUCT)).toEqual(
			reporterSelectableFor(SubjectKind.PRODUCT),
		);
		expect(values(SubjectKind.STORE)).toEqual(
			reporterSelectableFor(SubjectKind.STORE),
		);
		expect(values(SubjectKind.UNSPECIFIED)).toEqual([]);
	});

	it("gives every option a catalog label", () => {
		for (const o of reportCategoryOptions(
			uiTextFor("zh-TW"),
			SubjectKind.STORE,
		)) {
			expect(o.label).not.toContain("PolicyCategory");
		}
	});
});

describe("validateReportDraft", () => {
	const targetKind = SubjectKind.PRODUCT;

	it("requires a selectable category and a non-blank description", () => {
		expect(
			validateReportDraft({
				targetKind,
				category: undefined,
				description: "  ",
				orderNo: "",
			}),
		).toEqual({
			category: "categoryRequired",
			description: "descriptionRequired",
		});
	});

	it("rejects categories that do not apply to the reported target", () => {
		for (const category of [
			PolicyCategory.PRIVACY,
			PolicyCategory.SPAM,
			PolicyCategory.PLATFORM_ABUSE,
		]) {
			expect(
				validateReportDraft({
					targetKind,
					category,
					description: "x",
					orderNo: "",
				}).category,
			).toBe("categoryRequired");
		}
	});

	it("counts runes, not UTF-16 units", () => {
		const ok = "\u{1F600}".repeat(DESCRIPTION_MAX);
		expect(
			validateReportDraft({
				targetKind,
				category: PolicyCategory.FRAUD,
				description: ok,
				orderNo: "",
			}),
		).toEqual({});
		expect(
			validateReportDraft({
				targetKind,
				category: PolicyCategory.FRAUD,
				description: `${ok}x`,
				orderNo: "",
			}).description,
		).toBe("descriptionTooLong");
	});
});
