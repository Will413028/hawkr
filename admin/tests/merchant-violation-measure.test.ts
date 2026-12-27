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
		sourceReportIds: [],
		citedFindingIds: [],
		statement: "商品頁宣稱有機",
		note: "客服轉來兩筆檢舉",
		...patch,
	};
}

const KEY = (f: ViolationMeasureForm) => violationMeasureRequestKey("100", f);

test("來源通報換勾選順序：送出同一個請求（id 排序）、同一個鍵、沿用同一個 request_id", () => {
	const permutations = [
		["r1", "r2", "r3"],
		["r3", "r1", "r2"],
		["r2", "r3", "r1"],
		["r3", "r2", "r1"],
	];
	const first = form({ sourceReportIds: permutations[0] });
	for (const ids of permutations) {
		const f = form({ sourceReportIds: ids });
		assert.equal(KEY(f), KEY(first), `${ids.join(",")} 的鍵`);
		assert.deepEqual(
			buildCreateViolationMeasure("rid", "100", f),
			buildCreateViolationMeasure("rid", "100", first),
			`${ids.join(",")} 的請求`,
		);
	}
	const request = buildCreateViolationMeasure(
		"rid",
		"100",
		form({ sourceReportIds: ["r3", "r1", "r2"] }),
	);
	assert.deepEqual(
		request.measure?.case === "warning"
			? request.measure.value?.violation?.finding?.sourceReportIds
			: undefined,
		["r1", "r2", "r3"],
	);

	let n = 0;
	const generate = () => `id-${++n}`;
	const sent = requestIdFor(
		null,
		KEY(form({ sourceReportIds: ["r1", "r2"] })),
		generate,
	);
	assert.equal(
		requestIdFor(sent, KEY(form({ sourceReportIds: ["r2", "r1"] })), generate),
		sent,
	);
});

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
			sourceReportIds: ["r2", "r1"],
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
	assert.deepEqual(violation?.finding?.sourceReportIds, ["r1", "r2"]);
	assert.deepEqual(violation?.citedFindingIds, ["f1", "f2"]);
});

test("不同的集合還是不同的請求：少一筆或換一筆，鍵就不同", () => {
	assert.notEqual(
		KEY(form({ sourceReportIds: ["r1", "r2"] })),
		KEY(form({ sourceReportIds: ["r1"] })),
	);
	assert.notEqual(
		KEY(form({ sourceReportIds: ["r1", "r2"] })),
		KEY(form({ sourceReportIds: ["r1", "r3"] })),
	);
	assert.notEqual(
		KEY(form({ citedFindingIds: ["f1", "f2"] })),
		KEY(form({ citedFindingIds: ["f1"] })),
	);
	assert.notEqual(
		KEY(form({ sourceReportIds: ["x1"] })),
		KEY(form({ citedFindingIds: ["x1"] })),
	);
	assert.notEqual(
		KEY(form({ sourceReportIds: ["r1"] })),
		violationMeasureRequestKey("101", form({ sourceReportIds: ["r1"] })),
		"換店家是新請求",
	);
});

test("排序不改動呼叫端的選取清單", () => {
	const reports = ["r3", "r1", "r2"];
	const findings = ["f2", "f1"];
	const f = form({ sourceReportIds: reports, citedFindingIds: findings });
	KEY(f);
	buildCreateViolationMeasure("rid", "100", f);
	assert.deepEqual(reports, ["r3", "r1", "r2"]);
	assert.deepEqual(findings, ["f2", "f1"]);
});

test("違規依據的措施：從案件建立時請求帶 source_case_id（警告與停權都是），不是就不帶；來源案件算進 request_id 的鍵", () => {
	const warning = buildCreateViolationMeasure(
		"rid",
		"100",
		form({ sourceCaseId: "case-1" }),
	);
	assert.equal(warning.sourceCaseId, "case-1");
	const suspension = buildCreateViolationMeasure(
		"rid",
		"100",
		form({
			measure: { case: "suspension", endTime: "2026-12-01T10:00" },
			sourceCaseId: "case-1",
		}),
	);
	assert.equal(suspension.sourceCaseId, "case-1");
	assert.equal(
		"sourceCaseId" in buildCreateViolationMeasure("rid", "100", form()),
		false,
	);

	assert.equal(
		KEY(form({ sourceCaseId: undefined })),
		KEY(form({ sourceCaseId: "" })),
	);
	assert.notEqual(KEY(form({ sourceCaseId: "case-1" })), KEY(form()));
	assert.notEqual(
		KEY(form({ sourceCaseId: "case-1" })),
		KEY(form({ sourceCaseId: "case-2" })),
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
