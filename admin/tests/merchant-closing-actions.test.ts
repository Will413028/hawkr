import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import { TerminationOptionSchema } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import { TerminationGround } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";

import { minorToMoney } from "@hawkr/api/proto/money";
import { recordExternalPayoutRequest } from "../src/app/admin/anomalies/record-external-payout";
import {
	buildCreateTermination,
	cancelUnshippedChecked,
	type ReadyTerminationForm,
	type TerminationChoice,
	terminationRequestKey,
} from "../src/app/admin/merchants/[id]/measure";

function available(
	ground: TerminationGround,
	cancelUnshippedOrdersDefault: boolean,
): TerminationChoice {
	return {
		from: "available",
		option: create(TerminationOptionSchema, {
			ground,
			cancelUnshippedOrdersDefault,
		}),
		citedFindingIds: [],
	};
}

const DEFAULTS = [
	[TerminationGround.FRAUD, true],
	[TerminationGround.FOOD_SAFETY_INCIDENT, true],
	[TerminationGround.PLATFORM_SECURITY, true],
	[TerminationGround.LICENSE_REVOKED, true],
	[TerminationGround.BANKRUPTCY, false],
] as const;

test("勾選的預設跟著伺服器給的事由走，管理員改過就不再跟著切換", () => {
	for (const [ground, byDefault] of DEFAULTS) {
		const choice = available(ground, byDefault);
		assert.equal(cancelUnshippedChecked(choice, undefined, false), byDefault);
		assert.equal(cancelUnshippedChecked(choice, false, false), false);
		assert.equal(cancelUnshippedChecked(choice, true, false), true);
	}
	assert.equal(cancelUnshippedChecked(undefined, undefined, true), false);
});

test("關聯終止的預設跟著來源措施", () => {
	const linked: TerminationChoice = {
		from: "linked",
		option: create(TerminationOptionSchema, {
			ground: TerminationGround.LINKED_ACCOUNT,
		}),
		sourceMeasureId: "m1",
	};
	assert.equal(cancelUnshippedChecked(linked, undefined, true), true);
	assert.equal(cancelUnshippedChecked(linked, undefined, false), false);
});

test("沒改過勾選不送欄位，改過送管理員的值並換一個請求鍵", () => {
	const form: ReadyTerminationForm = {
		choice: available(TerminationGround.FRAUD, true),
		statement: "理由",
		note: "註記",
	};
	const sent = (override: boolean | undefined) => {
		const request = buildCreateTermination("r", "1", {
			...form,
			cancelOverride: override,
		});
		assert.equal(request.measure?.case, "termination");
		return request.measure?.case === "termination"
			? request.measure.value.cancelUnshippedOrders
			: undefined;
	};
	assert.equal(sent(undefined), undefined);
	assert.equal(sent(false), false);
	assert.notEqual(
		terminationRequestKey("1", form),
		terminationRequestKey("1", { ...form, cancelOverride: false }),
	);
});

test("登記撥付送清單上的未撥淨額、匯款日期與去頭尾空白的參考編號", () => {
	const amount = minorToMoney("TWD", 1234);
	assert.deepEqual(
		recordExternalPayoutRequest("po1", amount, "2026-12-24", "  REF-1 "),
		{
			paymentOrderId: "po1",
			expectedAmount: amount,
			transferredOn: { year: 2026, month: 12, day: 24 },
			reference: "REF-1",
		},
	);
	assert.equal(recordExternalPayoutRequest("po1", amount, "", "REF"), null);
	assert.equal(
		recordExternalPayoutRequest("po1", amount, "2026-12-24", "  "),
		null,
	);
});
