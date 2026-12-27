import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import {
	MeasureActorSchema,
	MeasureSystemCause,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";

import { measureActorText } from "../src/lib/measure-actor";

test("措施家族作者依 actor 型別共用顯示", () => {
	const admin = create(MeasureActorSchema, {
		actor: { case: "adminId", value: "123" },
	});
	const system = (cause: MeasureSystemCause) =>
		create(MeasureActorSchema, {
			actor: { case: "systemCause", value: cause },
		});

	assert.equal(measureActorText(admin), "操作者 ID：123");
	assert.equal(measureActorText(admin, "table"), "123");
	assert.equal(
		measureActorText(system(MeasureSystemCause.CONTENT_MATCH)),
		"操作者：系統（內容比對）",
	);
	assert.equal(
		measureActorText(system(MeasureSystemCause.CONTENT_MATCH), "table"),
		"系統（內容比對）",
	);
	assert.equal(
		measureActorText(system(MeasureSystemCause.CONTENT_MATCH), "revision"),
		"內容比對命中，自動下架",
	);
	assert.equal(
		measureActorText(system(MeasureSystemCause.STORE_CLOSED)),
		"店家關閉，預告終止隨之結束",
	);
	assert.equal(
		measureActorText(system(MeasureSystemCause.ACCOUNT_DELETED), "revision"),
		"帳號已刪除，處分隨之結束",
	);
	assert.equal(
		measureActorText(system(MeasureSystemCause.MEASURE_ENDED)),
		"操作者：系統",
	);
	assert.equal(
		measureActorText(system(MeasureSystemCause.MEASURE_ENDED), "table"),
		"系統",
	);
	assert.equal(
		measureActorText(system(MeasureSystemCause.MEASURE_ENDED), "revision"),
		"系統",
	);
	assert.equal(
		measureActorText(
			create(MeasureActorSchema, { actor: { case: undefined } }),
		),
		"-",
	);
});
