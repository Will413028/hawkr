import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import {
	PaymentMovementSchema,
	PaymentRefundSchema,
	PaymentSchema,
} from "@hawkr/api/gen/hawkr/admin/payment/v1alpha1/payment_pb";
import {
	PaymentAnomalyKind,
	PaymentAnomalyOutcome,
	PaymentAnomalyResolutionReason,
	PaymentMovementStatus,
	PaymentRefundStatus,
	PaymentStatus,
} from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import {
	EMPTY_RESOLVE_DRAFT,
	movementResolveTargets,
	NOTE_MAX_RUNES,
	paymentResolveTargets,
	RESOLVE_INVALID_TEXT,
	reasonOptions,
	reasonText,
	refundResolveTargets,
	resolveAnomalyRequest,
	validateResolveDraft,
} from "../src/app/admin/anomalies/resolve-anomaly";

const R = PaymentAnomalyResolutionReason;
const OK = { reason: R.OTHER, note: "checked at provider" } as const;

test("an outcome is required", () => {
	assert.equal(validateResolveDraft(EMPTY_RESOLVE_DRAFT), "outcome");
	assert.match(RESOLVE_INVALID_TEXT.outcome, /核對的結果/);
});

test("succeeded needs a non-blank evidence id; failed does not", () => {
	const succeeded = { outcome: "succeeded", evidence: "  ", ...OK } as const;
	assert.equal(validateResolveDraft(succeeded), "evidence");
	assert.match(RESOLVE_INVALID_TEXT.evidence, /物件 ID/);
	assert.equal(validateResolveDraft({ ...succeeded, evidence: "tr_1" }), null);
	assert.equal(
		validateResolveDraft({ outcome: "failed", evidence: "", ...OK }),
		null,
	);
});

test("the request carries kind, id, outcome and the trimmed evidence", () => {
	assert.deepEqual(
		resolveAnomalyRequest(
			{ slot: "movement", id: "t1" },
			{
				outcome: "succeeded",
				evidence: " tr_9 ",
				reason: R.DUPLICATE,
				note: "  dup  ",
			},
		),
		{
			kind: PaymentAnomalyKind.MOVEMENT,
			id: "t1",
			outcome: PaymentAnomalyOutcome.SUCCEEDED,
			evidence: "tr_9",
			reason: R.DUPLICATE,
			note: "dup",
		},
	);
});

test("a refund resolution names the attempt the admin saw", () => {
	const req = resolveAnomalyRequest(
		{ slot: "refund", id: "r1", attemptId: "a1" },
		{ outcome: "failed", evidence: "", ...OK },
	);
	assert.equal(req.attemptId, "a1");
});

test("a failed resolution never sends leftover evidence", () => {
	const req = resolveAnomalyRequest(
		{ slot: "payment", id: "p1" },
		{ outcome: "failed", evidence: "pi_typed_before", ...OK },
	);
	assert.equal(req.evidence, "");
	assert.equal(req.outcome, PaymentAnomalyOutcome.FAILED);
	assert.equal(req.kind, PaymentAnomalyKind.PAYMENT);
});

test("every slot maps to its own proto kind", () => {
	const kinds = (["payment", "refund", "movement"] as const).map(
		(slot) =>
			resolveAnomalyRequest(
				{ slot, id: "x" },
				{ outcome: "failed", evidence: "", ...OK },
			).kind,
	);
	assert.deepEqual(kinds, [
		PaymentAnomalyKind.PAYMENT,
		PaymentAnomalyKind.REFUND,
		PaymentAnomalyKind.MOVEMENT,
	]);
});

test("only ANOMALY payments and movements get a target", () => {
	assert.deepEqual(
		paymentResolveTargets(
			create(PaymentSchema, { id: "p1", status: PaymentStatus.ANOMALY }),
		),
		[{ slot: "payment", id: "p1" }],
	);
	assert.deepEqual(
		paymentResolveTargets(
			create(PaymentSchema, { id: "p2", status: PaymentStatus.SUCCEEDED }),
		),
		[],
	);
	assert.deepEqual(
		movementResolveTargets(
			create(PaymentMovementSchema, {
				id: "t1",
				status: PaymentMovementStatus.ANOMALY,
			}),
		),
		[{ slot: "movement", id: "t1" }],
	);
	assert.deepEqual(
		movementResolveTargets(
			create(PaymentMovementSchema, {
				id: "t2",
				status: PaymentMovementStatus.FAILED,
			}),
		),
		[],
	);
});

test("only an ANOMALY refund gets a target, and it is the refund itself", () => {
	assert.deepEqual(
		refundResolveTargets(
			create(PaymentRefundSchema, {
				id: "r1",
				status: PaymentRefundStatus.ANOMALY,
				currentAttemptId: "a1",
			}),
		),
		[{ slot: "refund", id: "r1", attemptId: "a1" }],
	);
	assert.deepEqual(
		refundResolveTargets(
			create(PaymentRefundSchema, {
				id: "r2",
				status: PaymentRefundStatus.SUCCEEDED,
			}),
		),
		[],
	);
});

test("a reason compatible with the outcome is required", () => {
	const base = { outcome: "succeeded", evidence: "tr_1", note: "n" } as const;
	assert.equal(
		validateResolveDraft({ ...base, reason: R.UNSPECIFIED }),
		"reason",
	);
	assert.equal(
		validateResolveDraft({ ...base, reason: R.PROVIDER_NOT_EXECUTED }),
		"reason",
	);
	assert.equal(
		validateResolveDraft({
			outcome: "failed",
			evidence: "",
			note: "n",
			reason: R.PROVIDER_EXECUTED_NOT_RECORDED,
		}),
		"reason",
	);
	assert.deepEqual(reasonOptions("succeeded"), [
		R.PROVIDER_EXECUTED_NOT_RECORDED,
		R.DUPLICATE,
		R.OTHER,
	]);
	assert.deepEqual(reasonOptions("failed"), [
		R.PROVIDER_NOT_EXECUTED,
		R.DUPLICATE,
		R.OTHER,
	]);
	assert.equal(reasonOptions("").length, 4);
});

test("reason labels come from the shared catalog, not UNKNOWN", () => {
	for (const reason of reasonOptions("")) {
		assert.notEqual(reasonText(reason), "未知");
	}
});

test("the note is required, measured after Go-style trim in runes, at most 255", () => {
	const draft = { outcome: "failed", evidence: "", reason: R.OTHER } as const;
	assert.equal(validateResolveDraft({ ...draft, note: " \u3000 " }), "note");
	assert.equal(
		validateResolveDraft({ ...draft, note: "字".repeat(NOTE_MAX_RUNES) }),
		null,
	);
	assert.equal(
		validateResolveDraft({ ...draft, note: "字".repeat(NOTE_MAX_RUNES + 1) }),
		"noteTooLong",
	);
	assert.equal(
		validateResolveDraft({
			...draft,
			note: ` ${"😀".repeat(NOTE_MAX_RUNES)} `,
		}),
		null,
	);
});
