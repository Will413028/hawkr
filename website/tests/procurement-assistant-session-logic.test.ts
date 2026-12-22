import assert from "node:assert/strict";
import test from "node:test";
import type { ProcurementCandidate } from "@/features/procurement-assistant/types";
import {
	applyOptimisticSelection,
	deliveryAreaText,
	deriveStageFromStatus,
	isTerminalCandidateStatus,
	prepareTurnSubmission,
	questionHasUnitOptions,
	shouldAutofocusHandoff,
	slotLabel,
} from "../features/procurement-assistant/session-logic";

test("exact retry 沿用 clientRequestId；只要使用者改過文字就建立新 key", () => {
	let sequence = 0;
	const createId = () => `cid-${++sequence}`;
	const first = prepareTurnSubmission(null, "  水果 50 箱  ", createId);
	assert.deepEqual(first, {
		clientRequestId: "cid-1",
		message: "水果 50 箱",
	});

	const exactRetry = prepareTurnSubmission(first, "水果 50 箱", createId);
	assert.equal(
		exactRetry,
		first,
		"相同 payload 應重用同一份 operation identity",
	);
	assert.equal(sequence, 1, "exact retry 不得產生第二個 key");

	const edited = prepareTurnSubmission(first, "水果 60 箱", createId);
	assert.deepEqual(edited, {
		clientRequestId: "cid-2",
		message: "水果 60 箱",
	});
});

test("handoff 只在桌面 autofocus，mobile/SSR 不主動叫出軟鍵盤", () => {
	assert.equal(shouldAutofocusHandoff(null), false);
	assert.equal(
		shouldAutofocusHandoff(() => ({ matches: false })),
		false,
	);
	assert.equal(
		shouldAutofocusHandoff(() => ({ matches: true })),
		true,
	);
});

test("deliveryAreaText shows the county and district names, never a code", () => {
	assert.equal(
		deliveryAreaText({
			regionCode: "TW",
			administrativeArea: "63000",
			locality: "63000030",
		}),
		"臺北市大安區",
	);
	assert.equal(
		deliveryAreaText({
			regionCode: "TW",
			administrativeArea: "63000",
			locality: "99999999",
		}),
		"臺北市",
	);
	assert.equal(deliveryAreaText(undefined), "");
});

test("slotLabel maps known keys and falls back to the key itself", () => {
	assert.equal(slotLabel("deliveryArea"), "配送地區");
	assert.equal(slotLabel("budgetPerUnit"), "單價預算");
	assert.equal(slotLabel("unknownKey"), "unknownKey");
});

test("slotLabel also recognizes the raw snake_case wire spellings from missingRequired/rejected[].key", () => {
	assert.equal(slotLabel("budget_per_unit"), "單價預算");
	assert.equal(slotLabel("delivery_address"), "配送地區");
	assert.equal(slotLabel("delivery_date"), "到貨日期");
	assert.equal(slotLabel("exact_match_required"), "是否需完全相符");
});

test("deriveStageFromStatus maps CLARIFYING to clarifying and everything else to ready", () => {
	assert.equal(deriveStageFromStatus("CLARIFYING"), "clarifying");
	assert.equal(deriveStageFromStatus("REQUIREMENT_READY"), "ready");
	assert.equal(deriveStageFromStatus("MATCHING"), "ready");
	assert.equal(deriveStageFromStatus("CANDIDATES_READY"), "ready");
});

test("isTerminalCandidateStatus 認得契約凍結後的終態", () => {
	assert.equal(isTerminalCandidateStatus("QUEUED"), false);
	assert.equal(isTerminalCandidateStatus("RUNNING"), false);
	assert.equal(isTerminalCandidateStatus("SUCCEEDED"), true);
	assert.equal(isTerminalCandidateStatus("FAILED"), true);
});

test("isTerminalCandidateStatus 不再認改名前的舊值", () => {
	const legacy = ["COMPLETED", "PARTIAL"] as unknown as Array<
		Parameters<typeof isTerminalCandidateStatus>[0]
	>;
	for (const status of legacy) {
		assert.equal(isTerminalCandidateStatus(status), false);
	}
});

test("applyOptimisticSelection flips only the targeted candidate and returns a new array", () => {
	const candidates: ProcurementCandidate[] = [
		{
			candidateId: "1",
			displayName: "A",
			matchedFacts: [],
			unverifiableFacts: [],
			factsAsOf: "2026-08-08T00:00:00Z",
			selected: false,
		},
		{
			candidateId: "2",
			displayName: "B",
			matchedFacts: [],
			unverifiableFacts: [],
			factsAsOf: "2026-08-08T00:00:00Z",
			selected: false,
		},
	];
	const next = applyOptimisticSelection(candidates, "1", true);
	assert.equal(next[0]?.selected, true);
	assert.equal(next[1]?.selected, false);
	assert.notEqual(next, candidates);
	assert.equal(candidates[0]?.selected, false);
});

test("questionHasUnitOptions 是『這題需不需要單位 chip』的單一權威來源——ClarifyQuestionCard 與 AssistantWorkspace 都要問同一個函式，不各自複製一份判斷式", () => {
	assert.equal(questionHasUnitOptions(null), false);
	assert.equal(questionHasUnitOptions(undefined), false);
	assert.equal(questionHasUnitOptions({ unitOptions: undefined }), false);
	assert.equal(questionHasUnitOptions({ unitOptions: [] }), false);
	assert.equal(
		questionHasUnitOptions({
			unitOptions: [{ optionId: "unit-box", label: "箱" }],
		}),
		true,
	);
});
