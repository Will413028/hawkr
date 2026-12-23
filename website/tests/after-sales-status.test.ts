import assert from "node:assert/strict";
import { test } from "node:test";
import {
	AFTER_SALE_APPEAL_LABEL,
	AFTER_SALE_STATUS_LABEL,
	afterSaleCanAppeal,
	afterSaleCanCancel,
	afterSaleCanSupplement,
	afterSaleDisplayLabel,
	afterSaleDisplayTone,
	afterSaleGroupOf,
	afterSaleIsAppealLocked,
	afterSaleIsAppealResolved,
	afterSaleIsUnderAppeal,
	afterSaleNarrative,
	afterSaleStatusLabel,
	afterSaleSteps,
	afterSaleTone,
	arbitrationEventLabel,
	arbitrationOutcomeLabel,
	returnLogisticsStatusLabel,
} from "../lib/after-sales/status";
import {
	AFTER_SALE_STATUS,
	type AfterSaleCase,
} from "../lib/after-sales/types";
import { AfterSaleAppealState } from "../lib/codemeta/generated";

function makeCase(overrides: Partial<AfterSaleCase> = {}): AfterSaleCase {
	return {
		caseNo: "AS001",
		orderNo: "O001",
		buyerId: "1",
		buyerName: "買家",
		status: AFTER_SALE_STATUS.PENDING,
		reason: "5001",
		description: "",
		refundableAmount: "100",
		returnShipmentNo: "",
		returnShippingMethod: "",
		createdAt: "2026-06-01T00:00:00Z",
		...overrides,
	};
}

test("afterSaleStatusLabel maps the return-logistics codes 26/27/28", () => {
	assert.equal(afterSaleStatusLabel("26"), "超商待取");
	assert.equal(afterSaleStatusLabel("27"), "退貨已送達");
	assert.equal(afterSaleStatusLabel("28"), "退貨失敗");
});

test("returnLogisticsStatusLabel lets case status 28 override stale provider text", () => {
	assert.equal(
		returnLogisticsStatusLabel(AFTER_SALE_STATUS.RETURN_FAILED, {
			shipmentStatus: "已送達",
		}),
		"退貨失敗",
	);
	assert.equal(
		returnLogisticsStatusLabel(AFTER_SALE_STATUS.RETURN_SHIPPING, {
			shipmentStatus: "28",
		}),
		"退貨失敗",
	);
});

test("afterSaleStatusLabel covers every AFTER_SALE_STATUS code and falls back on unknown", () => {
	for (const code of Object.values(AFTER_SALE_STATUS)) {
		assert.ok(
			AFTER_SALE_STATUS_LABEL[code],
			`missing label for status ${code}`,
		);
	}
	assert.equal(afterSaleStatusLabel("999"), "售後處理中");
});

test("afterSaleTone follows the status/tone matrix and defaults to muted", () => {
	assert.equal(afterSaleTone(AFTER_SALE_STATUS.PENDING), "warning");
	assert.equal(afterSaleTone(AFTER_SALE_STATUS.RETURN_AT_STORE), "info");
	assert.equal(afterSaleTone(AFTER_SALE_STATUS.RETURN_DELIVERED), "warning");
	assert.equal(afterSaleTone(AFTER_SALE_STATUS.RETURN_FAILED), "danger");
	assert.equal(afterSaleTone(AFTER_SALE_STATUS.CLOSED), "success");
	assert.equal(afterSaleTone(AFTER_SALE_STATUS.REJECTED), "danger");
	assert.equal(afterSaleTone(AFTER_SALE_STATUS.CANCELLED), "muted");
	assert.equal(afterSaleTone("999"), "muted");
});

test("afterSaleDisplayLabel folds 申訴仲裁中 over the raw status under appeal", () => {
	assert.equal(afterSaleDisplayLabel("60", "10"), AFTER_SALE_APPEAL_LABEL);
	assert.equal(afterSaleDisplayLabel("20", "20"), AFTER_SALE_APPEAL_LABEL);
	assert.equal(afterSaleDisplayLabel("60", "0"), afterSaleStatusLabel("60"));
	assert.equal(
		afterSaleDisplayLabel("0", undefined),
		afterSaleStatusLabel("0"),
	);
	assert.equal(afterSaleDisplayLabel("60", "30"), afterSaleStatusLabel("60"));
});

test("afterSaleDisplayTone uses warning under appeal, raw tone otherwise", () => {
	assert.equal(afterSaleDisplayTone("60", "10"), "warning");
	assert.equal(afterSaleDisplayTone("60", "0"), afterSaleTone("60"));
	assert.equal(afterSaleDisplayTone("40", undefined), afterSaleTone("40"));
});

const ALL_STATUSES = [
	"0",
	"20",
	"25",
	"26",
	"27",
	"28",
	"30",
	"40",
	"50",
	"60",
	"70",
];

test("afterSaleIsUnderAppeal treats undefined and empty appealState as no lock", () => {
	assert.equal(afterSaleIsUnderAppeal(undefined), false);
	assert.equal(afterSaleIsUnderAppeal(""), false);
	assert.equal(afterSaleIsUnderAppeal("10"), true);
});

test("appeal predicates read codemeta Values only — Names are not accepted", () => {
	assert.equal(afterSaleIsUnderAppeal("APPEALED"), false);
	assert.equal(afterSaleIsUnderAppeal("INVESTIGATING"), false);
	assert.equal(afterSaleIsAppealResolved("RESOLVED"), false);

	assert.equal(afterSaleIsUnderAppeal(AfterSaleAppealState.APPEALED), true);
	assert.equal(
		afterSaleIsUnderAppeal(AfterSaleAppealState.INVESTIGATING),
		true,
	);
	assert.equal(afterSaleIsUnderAppeal(AfterSaleAppealState.RESOLVED), false);
	assert.equal(afterSaleIsUnderAppeal(AfterSaleAppealState.NONE), false);
	assert.equal(afterSaleIsAppealResolved(AfterSaleAppealState.RESOLVED), true);
	assert.equal(afterSaleIsAppealResolved(AfterSaleAppealState.APPEALED), false);

	assert.equal(afterSaleIsAppealLocked(AfterSaleAppealState.NONE), false);
	assert.equal(afterSaleIsAppealLocked("NONE"), true);
	assert.equal(afterSaleIsAppealLocked(AfterSaleAppealState.APPEALED), true);
	assert.equal(afterSaleIsAppealLocked(AfterSaleAppealState.RESOLVED), true);
	assert.equal(afterSaleIsAppealLocked(undefined), false);
	assert.equal(afterSaleIsAppealLocked(""), false);
});

test("buyer actions are all gated off once under appeal", () => {
	assert.equal(afterSaleCanAppeal(true, undefined), true);
	assert.equal(afterSaleCanAppeal(true, "10"), false);
	assert.equal(afterSaleIsUnderAppeal("10"), true);
	assert.equal(afterSaleCanCancel(AFTER_SALE_STATUS.PENDING, "10"), false);
	assert.equal(afterSaleCanSupplement(AFTER_SALE_STATUS.PENDING, "10"), false);
});

test("afterSaleCanAppeal requires the backend canAppeal flag", () => {
	assert.equal(afterSaleCanAppeal(undefined, undefined), false);
	assert.equal(afterSaleCanAppeal(false, undefined), false);
	assert.equal(afterSaleCanAppeal(true, ""), true);
});

test("afterSaleCanCancel allows only 0 and never under appeal", () => {
	for (const status of ALL_STATUSES) {
		assert.equal(
			afterSaleCanCancel(status, undefined),
			status === AFTER_SALE_STATUS.PENDING,
			`status ${status}`,
		);
		assert.equal(afterSaleCanCancel(status, "10"), false);
	}
});

test("afterSaleCanSupplement allows 0/20 and never under appeal", () => {
	for (const status of ALL_STATUSES) {
		assert.equal(
			afterSaleCanSupplement(status, undefined),
			status === AFTER_SALE_STATUS.PENDING ||
				status === AFTER_SALE_STATUS.RETURN_PENDING,
			`status ${status}`,
		);
		assert.equal(afterSaleCanSupplement(status, "10"), false);
	}
});

test("empty status (before the detail loads) enables nothing", () => {
	assert.equal(afterSaleCanCancel("", undefined), false);
	assert.equal(afterSaleCanSupplement("", undefined), false);
});

test("afterSaleGroupOf buckets every status into the four filter groups", () => {
	const expectations: Array<[string, string]> = [
		["0", "pending"],
		["27", "pending"],
		["30", "pending"],
		["20", "returning"],
		["25", "returning"],
		["26", "returning"],
		["28", "returning"],
		["40", "refunding"],
		["50", "closed"],
		["60", "closed"],
		["70", "closed"],
	];
	for (const [status, group] of expectations) {
		assert.equal(
			afterSaleGroupOf(makeCase({ status })),
			group,
			`status ${status} should group as ${group}`,
		);
	}
});

test("afterSaleNarrative tells the rejected buyer about the appeal path", () => {
	const narrative = afterSaleNarrative(AFTER_SALE_STATUS.REJECTED);
	assert.ok(narrative.includes("申訴"));
	assert.ok(!narrative.includes("重啟"));
});

test("afterSaleNarrative covers 26/27/28 with distinct copy and has a fallback", () => {
	const atStore = afterSaleNarrative("26");
	const delivered = afterSaleNarrative("27");
	const failed = afterSaleNarrative("28");
	const fallback = afterSaleNarrative("999");
	assert.ok(atStore.includes("超商"));
	assert.ok(delivered.includes("確認收貨"));
	assert.ok(failed.includes("失敗"));
	assert.equal(new Set([atStore, delivered, failed]).size, 3);
	assert.equal(fallback, "售後處理中。");
	assert.ok(!atStore.includes(fallback));
});

test("afterSaleSteps marks 賣家審核 current while pending", () => {
	for (const status of [AFTER_SALE_STATUS.PENDING]) {
		const steps = afterSaleSteps(status);
		assert.equal(steps.length, 4);
		assert.deepEqual(
			steps.map((s) => s.state),
			["done", "current", "upcoming", "upcoming"],
		);
	}
});

test("afterSaleSteps puts the return-flow statuses (incl. 26/27/28) on step 3", () => {
	for (const status of ["20", "25", "26", "27", "28", "30", "40"]) {
		const steps = afterSaleSteps(status);
		assert.deepEqual(
			steps.map((s) => s.state),
			["done", "done", "current", "upcoming"],
			`status ${status}`,
		);
	}
});

test("afterSaleSteps completes all steps when closed", () => {
	assert.deepEqual(
		afterSaleSteps(AFTER_SALE_STATUS.CLOSED).map((s) => s.state),
		["done", "done", "done", "done"],
	);
});

test("afterSaleSteps fails the final step for rejected/cancelled", () => {
	for (const status of [
		AFTER_SALE_STATUS.REJECTED,
		AFTER_SALE_STATUS.CANCELLED,
	]) {
		assert.deepEqual(
			afterSaleSteps(status).map((s) => s.state),
			["done", "done", "done", "failed"],
		);
	}
});

test("afterSaleSteps treats an unknown status as freshly applied", () => {
	assert.deepEqual(
		afterSaleSteps("999").map((s) => s.state),
		["current", "upcoming", "upcoming", "upcoming"],
	);
});

test("arbitrationOutcomeLabel accepts codemeta names, ordinals and passes unknowns through", () => {
	assert.equal(arbitrationOutcomeLabel("FULL_REFUND"), "全額退款");
	assert.equal(arbitrationOutcomeLabel("2"), "部分退款");
	assert.equal(arbitrationOutcomeLabel("REJECT_APPEAL"), "駁回申訴");
	assert.equal(arbitrationOutcomeLabel("SOMETHING_NEW"), "SOMETHING_NEW");
});

test("arbitrationEventLabel accepts names and ordinals", () => {
	assert.equal(arbitrationEventLabel("APPEAL_SUBMITTED"), "申訴提交");
	assert.equal(arbitrationEventLabel("2"), "平台裁決");
	assert.equal(arbitrationEventLabel("UNKNOWN"), "UNKNOWN");
});

test("afterSaleGroupOf buckets an appealed case as active 待處理, not 已結案", () => {
	assert.equal(
		afterSaleGroupOf(makeCase({ status: "60", appealState: "10" })),
		"pending",
	);
	assert.equal(afterSaleGroupOf(makeCase({ status: "60" })), "closed");
});
