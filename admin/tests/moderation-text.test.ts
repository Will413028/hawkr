import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import { CaseReportSchema } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { SubjectKind } from "@hawkr/api/gen/hawkr/common/v1alpha1/subject_kind_pb";
import {
	actionsFor,
	categoriesFor,
	type DecideAction,
	reporterKindText,
	reporterParty,
	TARGET_KIND_OPTIONS,
	targetKindText,
} from "../src/app/admin/moderation/moderation-text";
import {
	COMMUNITY_ASSESSABLE_CATEGORIES,
	categoriesForSubjectKinds,
} from "../src/lib/policy-category";

test("對象種類的篩選選項涵蓋契約的每個種類（不含 UNSPECIFIED），各有文字", () => {
	const all = Object.values(SubjectKind)
		.filter((v): v is SubjectKind => typeof v === "number")
		.filter((v) => v !== SubjectKind.UNSPECIFIED);
	assert.deepEqual(
		[...TARGET_KIND_OPTIONS].sort((a, b) => a - b),
		all.sort((a, b) => a - b),
	);
	for (const kind of TARGET_KIND_OPTIONS) {
		assert.notEqual(targetKindText(kind), "");
	}
});

test("每種對象可用的處置與伺服器的 AllowedOn 一致", () => {
	const buyer: readonly DecideAction[] = ["warn", "restrict", "ban"];
	const hidden: readonly DecideAction[] = ["hide", ...buyer];
	const want = new Map<SubjectKind, readonly DecideAction[]>([
		[SubjectKind.POST, ["takedown"]],
		[SubjectKind.COMMENT, [...hidden, "takedown"]],
		[SubjectKind.FORUM_ENTRY, [...hidden, "takedown"]],
		[SubjectKind.BUYER, buyer],
		[SubjectKind.REVIEW, hidden],
		[SubjectKind.CHAT_MESSAGE, [...hidden, "takedown"]],
		[SubjectKind.REVIEW_REPLY, ["takedown"]],
		[SubjectKind.PRODUCT, ["takedown"]],
		[SubjectKind.STORE, []],
	]);
	for (const kind of TARGET_KIND_OPTIONS) {
		assert.deepEqual(actionsFor(kind), want.get(kind), String(kind));
	}
	assert.deepEqual(actionsFor(SubjectKind.UNSPECIFIED), []);
});

test("下架類別依案件目標種類從生成表推導；買家處置使用社群清單", () => {
	for (const [target, kind] of [
		[SubjectKind.POST, SubjectKind.POST],
		[SubjectKind.COMMENT, SubjectKind.COMMENT],
		[SubjectKind.FORUM_ENTRY, SubjectKind.FORUM_ENTRY],
		[SubjectKind.CHAT_MESSAGE, SubjectKind.CHAT_MESSAGE],
		[SubjectKind.REVIEW_REPLY, SubjectKind.REVIEW_REPLY],
		[SubjectKind.PRODUCT, SubjectKind.PRODUCT],
	] as const) {
		assert.deepEqual(
			categoriesFor("takedown", target),
			categoriesForSubjectKinds([kind]),
		);
	}
	assert.ok(
		!categoriesFor("takedown", SubjectKind.POST).includes(
			PolicyCategory.FOOD_SAFETY,
		),
	);
	assert.deepEqual(
		categoriesFor("warn", SubjectKind.BUYER),
		COMMUNITY_ASSESSABLE_CATEGORIES,
	);
	assert.ok(!actionsFor(SubjectKind.REVIEW).includes("takedown"));
});

test("檢舉人文字區分買家與店家", () => {
	const buyer = create(CaseReportSchema, {
		reporter: { case: "reporterBuyerId", value: "5" },
	});
	const store = create(CaseReportSchema, {
		reporter: { case: "reporterStoreId", value: "7" },
	});
	assert.equal(reporterKindText(buyer), "檢舉人（買家）");
	assert.deepEqual(reporterParty(buyer), { kind: "buyer", id: "5" });
	assert.equal(reporterKindText(store), "檢舉人（店家）");
	assert.deepEqual(reporterParty(store), { kind: "store", id: "7" });
});
