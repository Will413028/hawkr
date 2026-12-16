import type { ProcurementStage } from "./types";

export type AgentMotionState =
	| "IDLE"
	| "SUBMITTING"
	| "UNDERSTANDING"
	| "SEARCHING"
	| "VERIFYING"
	| "BUILDING_ARTIFACT"
	| "WAITING_FOR_INPUT"
	| "SUCCESS"
	| "RECOVERABLE_ERROR"
	| "RECONNECTING";

export interface SpriteMotion {
	loop: boolean;

	label: string;
}

export const SPRITE_MOTION: Readonly<Record<AgentMotionState, SpriteMotion>> =
	Object.freeze({
		IDLE: { loop: false, label: "Hawkr Agent 待命中" },
		SUBMITTING: {
			loop: false,
			label: "Hawkr Agent 正在送出你的需求",
		},
		UNDERSTANDING: {
			loop: true,
			label: "Hawkr Agent 正在讀你的需求",
		},
		SEARCHING: { loop: true, label: "Hawkr Agent 正在找貨" },
		VERIFYING: { loop: true, label: "Hawkr Agent 正在核對" },
		BUILDING_ARTIFACT: {
			loop: true,
			label: "Hawkr Agent 正在整理結果",
		},
		WAITING_FOR_INPUT: {
			loop: false,
			label: "Hawkr Agent 需要你補一項資訊",
		},
		SUCCESS: { loop: false, label: "Hawkr Agent 已完成" },
		RECOVERABLE_ERROR: {
			loop: false,
			label: "Hawkr Agent 遇到需要你處理的狀況",
		},
		RECONNECTING: {
			loop: false,
			label: "Hawkr Agent 正在重新連線",
		},
	});

export const PRE_ACK_MOTION_STATES: readonly AgentMotionState[] = Object.freeze(
	["IDLE", "SUBMITTING"],
);

export function spriteMotion(state: AgentMotionState): SpriteMotion {
	return SPRITE_MOTION[state];
}

const STEP_MOTION: Readonly<Record<string, AgentMotionState>> = Object.freeze({
	UNDERSTAND_INPUT: "UNDERSTANDING",
	EXTRACT_SLOTS: "UNDERSTANDING",
	CAPTURE_ITEM: "UNDERSTANDING",
	CAPTURE_QUANTITY: "UNDERSTANDING",
	CAPTURE_UNIT: "UNDERSTANDING",
	CAPTURE_PACKAGING: "UNDERSTANDING",
	CAPTURE_BUDGET: "UNDERSTANDING",
	CAPTURE_CITY: "UNDERSTANDING",
	CAPTURE_DATE: "UNDERSTANDING",
	CAPTURE_EXACT_MATCH: "UNDERSTANDING",
	PICK_NEXT_QUESTION: "UNDERSTANDING",
	VALIDATE_SLOTS: "VERIFYING",
	SLOTS_REJECTED: "VERIFYING",
	VERIFY_ORIGIN: "VERIFYING",
	CHECK_STOCK: "VERIFYING",
	COMPARE: "VERIFYING",
	SEARCH_PLATFORM: "SEARCHING",
	READ_SELLER: "SEARCHING",
	REQUIREMENT_READY: "BUILDING_ARTIFACT",
	RANK_CANDIDATES: "BUILDING_ARTIFACT",
	SUMMARIZE: "BUILDING_ARTIFACT",
	DEGRADED_FALLBACK: "RECOVERABLE_ERROR",
	FAILED: "RECOVERABLE_ERROR",
});

export function motionForStep(code: string): AgentMotionState {
	return STEP_MOTION[code] ?? "UNDERSTANDING";
}

export interface MotionSignals {
	hasError: boolean;

	pending: boolean;

	latestStepCode: string | null;

	awaitingInput: boolean;
	stage: ProcurementStage;
}

export function deriveMotionState(signals: MotionSignals): AgentMotionState {
	if (signals.hasError) return "RECOVERABLE_ERROR";
	if (signals.pending) {
		return signals.latestStepCode
			? motionForStep(signals.latestStepCode)
			: "SUBMITTING";
	}
	if (signals.awaitingInput) return "WAITING_FOR_INPUT";
	if (signals.stage === "searching") return "SEARCHING";
	if (signals.stage === "candidates") return "SUCCESS";
	return "IDLE";
}
