import assert from "node:assert/strict";
import test from "node:test";
import { MeasureKind } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { ViolationSeverity } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { requestIdFor } from "../src/app/admin/merchants/[id]/measure";
import {
	buildCreateViolationMeasure,
	type ViolationMeasureForm,
	violationMeasureRequestKey,
} from "../src/app/admin/merchants/[id]/violation-measure";

function form(patch: Partial<ViolationMeasureForm> = {}): ViolationMeasureForm {
	return {
		measure: { case: "warning" },
		category: PolicyCategory.FRAUD,
		severity: ViolationSeverity.HIGH,
		citedFindingIds: [],
		statement: "商品頁宣稱有機",
		note: "客服轉來兩筆檢舉",
		...patch,
	};
}

const KEY = (f: ViolationMeasureForm) => violationMeasureRequestKey("100", f);

test("引用的認定換勾選順序：停權與警告都是同一個請求、同一個鍵", () => {
	const endTime = "2099-01-01T00:00";
	for (const measure of [
		{ case: "warning" },
		{ case: "suspension", endTime },
	] as const) {
		const a = form({
			measure,
			citedFindingIds: ["f1", "f2"],
		});
		const b = { ...a, citedFindingIds: ["f2", "f1"] };
		assert.equal(KEY(a), KEY(b));
		assert.deepEqual(
			buildCreateViolationMeasure("rid", "100", a),
			buildCreateViolationMeasure("rid", "100", b),
		);
	}
	const suspension = buildCreateViolationMeasure(
		"rid",
		"100",
		form({
			measure: { case: "suspension", endTime },
			citedFindingIds: ["f2", "f1"],
		}),
	);
	assert.equal(suspension.measure?.case, "suspension");
	const basis =
		suspension.measure?.case === "suspension"
			? suspension.measure.value?.basis
			: undefined;
	assert.equal(basis?.case, "violation");
	const violation = basis?.case === "violation" ? basis.value : undefined;
	assert.deepEqual(violation?.citedFindingIds, ["f1", "f2"]);
});

test("不同的集合還是不同的請求：少一筆或換一筆，鍵就不同", () => {
	assert.notEqual(
		KEY(form({ citedFindingIds: ["f1", "f2"] })),
		KEY(form({ citedFindingIds: ["f1"] })),
	);
	assert.notEqual(
		KEY(form({ citedFindingIds: ["f1", "f2"] })),
		KEY(form({ citedFindingIds: ["f1", "f3"] })),
	);
	assert.notEqual(
		KEY(form({ citedFindingIds: ["f1"] })),
		violationMeasureRequestKey("101", form({ citedFindingIds: ["f1"] })),
		"換店家是新請求",
	);
});

test("引用順序的排序不改動呼叫端的選取清單；換勾選順序沿用同一個 request_id", () => {
	const findings = ["f2", "f1"];
	const f = form({ citedFindingIds: findings });
	KEY(f);
	buildCreateViolationMeasure("rid", "100", f);
	assert.deepEqual(findings, ["f2", "f1"]);

	let n = 0;
	const generate = () => `id-${++n}`;
	const sent = requestIdFor(
		null,
		KEY(form({ citedFindingIds: ["f1", "f2"] })),
		generate,
	);
	assert.equal(
		requestIdFor(sent, KEY(form({ citedFindingIds: ["f2", "f1"] })), generate),
		sent,
	);
});

test("違規依據的措施：從案件建立時請求帶 case_id（警告與停權都是），不是就不帶；案件算進 request_id 的鍵", () => {
	const warning = buildCreateViolationMeasure(
		"rid",
		"100",
		form({ caseId: "case-1" }),
	);
	assert.equal(warning.caseId, "case-1");
	const suspension = buildCreateViolationMeasure(
		"rid",
		"100",
		form({
			measure: { case: "suspension", endTime: "2026-12-01T10:00" },
			caseId: "case-1",
		}),
	);
	assert.equal(suspension.caseId, "case-1");
	assert.equal(
		"caseId" in buildCreateViolationMeasure("rid", "100", form()),
		false,
	);

	assert.equal(KEY(form({ caseId: undefined })), KEY(form({ caseId: "" })));
	assert.notEqual(KEY(form({ caseId: "case-1" })), KEY(form()));
	assert.notEqual(
		KEY(form({ caseId: "case-1" })),
		KEY(form({ caseId: "case-2" })),
	);
});

test("從主管機關來函建立：請求帶 source_authority_order_id，新認定另帶來源來函（集合，排序）；沒有來函時兩者都不出現；來函進 request_id 的鍵", () => {
	const warning = buildCreateViolationMeasure(
		"rid",
		"100",
		form({
			sourceAuthorityOrderId: "o-1",
			sourceAuthorityOrderIds: ["o-2", "o-1"],
		}),
	) as {
		sourceAuthorityOrderId?: string;
		measure: {
			value: { violation: { finding: { sourceAuthorityOrderIds: string[] } } };
		};
	};
	assert.equal(warning.sourceAuthorityOrderId, "o-1");
	assert.deepEqual(
		warning.measure.value.violation.finding.sourceAuthorityOrderIds,
		["o-1", "o-2"],
	);
	assert.ok(
		!(
			"sourceAuthorityOrderId" in
			buildCreateViolationMeasure("rid", "100", form())
		),
	);
	assert.equal(KEY(form({ sourceAuthorityOrderId: "" })), KEY(form()));
	assert.notEqual(KEY(form({ sourceAuthorityOrderId: "o-1" })), KEY(form()));
	assert.notEqual(KEY(form({ sourceAuthorityOrderIds: ["o-1"] })), KEY(form()));
	assert.equal(
		KEY(form({ sourceAuthorityOrderIds: ["o-2", "o-1"] })),
		KEY(form({ sourceAuthorityOrderIds: ["o-1", "o-2"] })),
	);
});
