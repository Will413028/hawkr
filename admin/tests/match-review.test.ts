import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import {
	LiftReason,
	type MatchReview,
	MatchReviewDecision,
	MatchReviewSchema,
	MatchReviewStatus,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { SubjectKind } from "@hawkr/api/gen/hawkr/common/v1alpha1/subject_kind_pb";
import { ViolationSeverity } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import {
	buildConfirm,
	buildRelease,
	canResolve,
	confirmCategoryOptions,
	contentHref,
	EMPTY_CONFIRM_FORM,
	matchReviewStatusBadge,
	validateConfirm,
} from "../src/app/admin/match-reviews/match-review";

const review = (
	patch: Partial<Omit<MatchReview, "$typeName" | "$unknown">> = {},
) =>
	create(MatchReviewSchema, {
		id: "mr1",
		etag: "3",
		status: MatchReviewStatus.OPEN,
		contentKind: SubjectKind.PRODUCT,
		contentId: "p1",
		canResolve: true,
		...patch,
	});

test("確認重刊送出認定欄位與判定", () => {
	assert.deepEqual(
		buildConfirm(review(), {
			category: PolicyCategory.COUNTERFEIT,
			severity: ViolationSeverity.HIGH,
			statement: "  與已下架商品相同  ",
			note: " 圖片一致 ",
			images: { ids: [], none: false },
		}),
		{
			id: "mr1",
			etag: "3",
			decision: MatchReviewDecision.CONFIRM,
			category: PolicyCategory.COUNTERFEIT,
			severity: ViolationSeverity.HIGH,
			statement: "與已下架商品相同",
			note: "圖片一致",
		},
	);
});

test("確認重刊留空時沿用原認定（送 UNSPECIFIED）", () => {
	const req = buildConfirm(review(), EMPTY_CONFIRM_FORM);
	assert.equal(req.decision, MatchReviewDecision.CONFIRM);
	assert.equal(req.category, PolicyCategory.UNSPECIFIED);
	assert.equal(req.severity, ViolationSeverity.UNSPECIFIED);
});

test("放行不帶認定欄位", () => {
	const correction = { reason: LiftReason.NO_VIOLATION, seenSampleIds: [] };
	assert.deepEqual(buildRelease(review(), " 不同商品 ", correction), {
		correction,
		id: "mr1",
		etag: "3",
		decision: MatchReviewDecision.RELEASE,
		note: "不同商品",
	});
});

test("類別只能選適用這種內容的", () => {
	const options = confirmCategoryOptions(review());
	assert.ok(options.includes(PolicyCategory.COUNTERFEIT));
	assert.ok(!options.includes(PolicyCategory.HARASSMENT));
	const bad = { ...EMPTY_CONFIRM_FORM, category: PolicyCategory.HARASSMENT };
	assert.ok(validateConfirm(review(), bad));
	assert.throws(() => buildConfirm(review(), bad));
	const post = review({ contentKind: SubjectKind.POST });
	assert.ok(confirmCategoryOptions(post).includes(PolicyCategory.HARASSMENT));
});

test("只有 OPEN 且可判定時顯示判定按鈕", () => {
	assert.equal(canResolve(review()), true);
	assert.equal(canResolve(review({ canResolve: false })), false);
	assert.equal(
		canResolve(review({ status: MatchReviewStatus.RELEASED })),
		false,
	);
});

test("狀態標籤與內容連結", () => {
	assert.equal(matchReviewStatusBadge(MatchReviewStatus.OPEN).label, "待審");
	assert.equal(
		matchReviewStatusBadge(MatchReviewStatus.CONFIRMED).label,
		"已確認重刊",
	);
	assert.equal(
		matchReviewStatusBadge(MatchReviewStatus.UNSPECIFIED).label,
		"未知狀態",
	);
	assert.equal(contentHref(review()), "/admin/products/p1");
	assert.equal(
		contentHref(review({ contentKind: SubjectKind.POST })),
		undefined,
	);
});
