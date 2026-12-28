import assert from "node:assert/strict";
import test from "node:test";
import { MeasureKind } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import { ReportMark } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import {
	MeasureState,
	ViolationSeverity,
} from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import {
	calendarDateText,
	derivedMeasureText,
} from "../src/app/admin/authority-orders/authority-text";
import {
	buildChangeSeverity,
	buildCreateCaseNote,
	buildMarkReport,
	reportMarkText,
	validateSeverity,
} from "../src/app/admin/moderation/case-actions";
import {
	actorTimeText,
	timeText,
} from "../src/app/admin/moderation/case-snapshot";
import { T0, ts } from "./fixtures/report-fixtures";

test("改嚴重度：要選嚴重度、不能和目前相同、原因必填且最多 2000 字；請求帶 etag", () => {
	const cur = ViolationSeverity.HIGH;
	assert.equal(
		validateSeverity(
			{ severity: ViolationSeverity.UNSPECIFIED, note: "x" },
			cur,
		),
		"請選擇嚴重度。",
	);
	assert.equal(
		validateSeverity({ severity: cur, note: "x" }, cur),
		"嚴重度和目前相同。",
	);
	for (const note of ["   ", "字".repeat(2001)]) {
		assert.equal(
			validateSeverity({ severity: ViolationSeverity.LOW, note }, cur),
			"請填寫原因，最多 2000 字。",
		);
	}
	assert.equal(
		validateSeverity(
			{ severity: ViolationSeverity.LOW, note: "字".repeat(2000) },
			cur,
		),
		undefined,
	);
	assert.deepEqual(
		buildChangeSeverity(
			{ id: "c1", etag: "e1" },
			{ severity: ViolationSeverity.LOW, note: " 原因 " },
		),
		{ id: "c1", severity: ViolationSeverity.LOW, note: "原因", etag: "e1" },
	);
});

test("案件的註記：去掉前後空白，掛在 case_id", () => {
	assert.deepEqual(buildCreateCaseNote("c1", "  已電話聯繫賣家 "), {
		caseId: "c1",
		note: { body: "已電話聯繫賣家" },
	});
});

test("標記的請求：設定帶 mark，清除帶 clear，兩者都帶案件 etag；文字取自共用目錄", () => {
	assert.deepEqual(buildMarkReport("r1", "e1", ReportMark.INSUFFICIENT), {
		reportId: "r1",
		etag: "e1",
		change: { case: "mark", value: ReportMark.INSUFFICIENT },
	});
	assert.deepEqual(buildMarkReport("r1", "e1", "clear"), {
		reportId: "r1",
		etag: "e1",
		change: { case: "clear", value: true },
	});
	assert.deepEqual(
		[ReportMark.INSUFFICIENT, ReportMark.DUPLICATE, ReportMark.ABUSIVE].map(
			reportMarkText,
		),
		["內容不足", "重複檢舉", "濫用檢舉"],
	);
});

test("時間顯示台北時間到分鐘；沒有時間是「-」；沒有日期是「-」", () => {
	assert.equal(timeText(ts(T0)), "2026/10/18 10:00");
	assert.equal(timeText(undefined), "-");
	assert.equal(actorTimeText("9001", ts(T0)), "9001・2026/10/18 10:00");
	assert.equal(actorTimeText("", undefined), "-");
	assert.equal(calendarDateText(undefined), "-");
	assert.equal(
		calendarDateText({ year: 2026, month: 3, day: 5 }),
		"2026/03/05",
	);
});

test("導出的措施：「{種類}・{狀態}・措施 {id}」", () => {
	assert.equal(
		derivedMeasureText({
			id: "m1",
			kind: MeasureKind.SUSPENSION,
			state: MeasureState.ACTIVE,
		}),
		"停權・停權中・措施 m1",
	);
});
