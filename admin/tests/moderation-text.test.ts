import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import { CaseReportSchema } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { ReportTargetKind } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { ContentKind } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	actionsFor,
	categoriesFor,
	type DecideAction,
	reporterText,
	TARGET_KIND_OPTIONS,
	targetKindText,
} from "../src/app/admin/moderation/moderation-text";
import {
	COMMUNITY_ASSESSABLE_CATEGORIES,
	categoriesForContentKinds,
} from "../src/lib/policy-category";

test("對象種類的篩選選項涵蓋契約的每個種類（不含 UNSPECIFIED），各有文字", () => {
	const all = Object.values(ReportTargetKind)
		.filter((v): v is ReportTargetKind => typeof v === "number")
		.filter((v) => v !== ReportTargetKind.UNSPECIFIED);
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
	const want = new Map<ReportTargetKind, readonly DecideAction[]>([
		[ReportTargetKind.POST, ["takedown"]],
		[ReportTargetKind.COMMENT, [...hidden, "takedown"]],
		[ReportTargetKind.FORUM_ENTRY, [...hidden, "takedown"]],
		[ReportTargetKind.BUYER, buyer],
		[ReportTargetKind.REVIEW, hidden],
		[ReportTargetKind.CHAT_MESSAGE, [...hidden, "takedown"]],
		[ReportTargetKind.REVIEW_REPLY, ["takedown"]],
		[ReportTargetKind.PRODUCT, ["takedown"]],
		[ReportTargetKind.STORE, []],
	]);
	for (const kind of TARGET_KIND_OPTIONS) {
		assert.deepEqual(actionsFor(kind), want.get(kind), String(kind));
	}
	assert.deepEqual(actionsFor(ReportTargetKind.UNSPECIFIED), []);
});

test("下架類別依案件目標種類從生成表推導；買家處置使用社群清單", () => {
	for (const [target, kind] of [
		[ReportTargetKind.POST, ContentKind.POST],
		[ReportTargetKind.COMMENT, ContentKind.COMMENT],
		[ReportTargetKind.FORUM_ENTRY, ContentKind.FORUM_ENTRY],
		[ReportTargetKind.CHAT_MESSAGE, ContentKind.CHAT_MESSAGE],
		[ReportTargetKind.REVIEW_REPLY, ContentKind.REVIEW_REPLY],
		[ReportTargetKind.PRODUCT, ContentKind.PRODUCT],
	] as const) {
		assert.deepEqual(
			categoriesFor("takedown", target),
			categoriesForContentKinds([kind]),
		);
	}
	assert.ok(
		!categoriesFor("takedown", ReportTargetKind.POST).includes(
			PolicyCategory.FOOD_SAFETY,
		),
	);
	assert.deepEqual(
		categoriesFor("warn", ReportTargetKind.BUYER),
		COMMUNITY_ASSESSABLE_CATEGORIES,
	);
	assert.deepEqual(categoriesFor("takedown", ReportTargetKind.REVIEW), []);
});

test("檢舉人文字區分買家與店家", () => {
	const buyer = create(CaseReportSchema, {
		reporter: { case: "reporterBuyerId", value: "5" },
	});
	const store = create(CaseReportSchema, {
		reporter: { case: "reporterStoreId", value: "7" },
	});
	assert.equal(reporterText(buyer), "檢舉人（買家）5");
	assert.equal(reporterText(store), "檢舉人（店家）7");
});
