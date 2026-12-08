import type { AppIconName } from "@/components/shared/AppIcon";

export type AgentStepStatus = "RUNNING" | "SUCCEEDED" | "SKIPPED" | "FAILED";

export function isStepSucceeded(status: AgentStepStatus): boolean {
	return status === "SUCCEEDED";
}

export interface AgentStep {
	code: string;
	status: AgentStepStatus;

	label?: string;

	text?: string;
	durationMs?: number;

	safeArgs?: Record<string, string>;
}

export const STEP_ICON: Record<string, AppIconName> = {
	UNDERSTAND_INPUT: "message",
	EXTRACT_SLOTS: "document",
	CAPTURE_ITEM: "leaf",
	CAPTURE_QUANTITY: "cubes",
	CAPTURE_UNIT: "category",
	CAPTURE_PACKAGING: "box",
	CAPTURE_BUDGET: "wallet",
	CAPTURE_CITY: "pin",
	CAPTURE_DATE: "calendar",
	CAPTURE_EXACT_MATCH: "scan",
	VALIDATE_SLOTS: "filter",
	CROP_GATE: "folder",
	SLOTS_REJECTED: "info",
	PICK_NEXT_QUESTION: "info",
	REQUIREMENT_READY: "check",
	SEARCH_CANDIDATES: "people",
	SEARCH_PLATFORM: "search",
	READ_SELLER: "user",
	COMPARE: "reorder",
	VERIFY_ORIGIN: "location",
	CHECK_STOCK: "stock",
	RANK_CANDIDATES: "graph",
	SUMMARIZE: "clipboard",
	DEGRADED_FALLBACK: "info",
};

export const STEP_FALLBACK_LABELS: Record<string, string> = {
	UNDERSTAND_INPUT: "讀你寫的需求",
	EXTRACT_SLOTS: "抓出品項、數量和交期",
	CAPTURE_ITEM: "抓到你要的品項",
	CAPTURE_QUANTITY: "抓到數量",
	CAPTURE_UNIT: "抓到單位",
	CAPTURE_PACKAGING: "抓到包裝方式",
	CAPTURE_BUDGET: "抓到你的預算",
	CAPTURE_CITY: "抓到送達縣市",
	CAPTURE_DATE: "抓到到貨日",
	CAPTURE_EXACT_MATCH: "抓到要不要完全相符",
	VALIDATE_SLOTS: "核對條件合不合理",
	CROP_GATE: "核對品項分類",
	SLOTS_REJECTED: "有幾個條件先擱著",
	PICK_NEXT_QUESTION: "看還缺什麼關鍵資訊",
	REQUIREMENT_READY: "需求齊了",
	SEARCH_CANDIDATES: "搜尋候選供應商",
	SEARCH_PLATFORM: "找平台內的候選資料",
	READ_SELLER: "讀這筆候選的公開資料",
	COMPARE: "把公開條件放在一起比",
	VERIFY_ORIGIN: "整理產地欄位",
	CHECK_STOCK: "標出仍需商家確認的供貨資訊",
	RANK_CANDIDATES: "整理候選資料順序",
	SUMMARIZE: "整理這一輪已提供的事實",
	DEGRADED_FALLBACK: "解析不穩，改用簡化方式",
};

export function stepIcon(code: string): AppIconName {
	return STEP_ICON[code] ?? "clock";
}

const DYNAMIC_LABEL_TEMPLATES: Record<
	string,
	(args: Record<string, string>) => string | undefined
> = {
	EXTRACT_SLOTS: (args) =>
		args.item && args.city
			? `抓到你要送到【${args.city}】的【${args.item}】`
			: undefined,
	PICK_NEXT_QUESTION: (args) =>
		args.item ? `已經抓到【${args.item}】，看還缺什麼` : undefined,
	REQUIREMENT_READY: (args) =>
		args.item && args.city
			? `條件都齊了：【${args.item}】送到【${args.city}】`
			: undefined,
};

export function stepLabel(
	step: Pick<AgentStep, "code" | "label" | "safeArgs" | "text">,
): string {
	if (step.text) return step.text;
	const dynamic =
		step.safeArgs && DYNAMIC_LABEL_TEMPLATES[step.code]?.(step.safeArgs);
	return dynamic ?? STEP_FALLBACK_LABELS[step.code] ?? "處理中";
}

export function isPublicAgentStepCode(code: string): boolean {
	return Object.hasOwn(STEP_FALLBACK_LABELS, code);
}

export function mergeLiveStep(
	steps: AgentStep[],
	next: AgentStep,
): AgentStep[] {
	const idx = steps.findIndex((s) => s.code === next.code);
	if (idx === -1) return [...steps, next];
	const prev = steps[idx];
	const staleRunning =
		isStepSucceeded(prev.status) && next.status === "RUNNING";
	const merged: AgentStep = {
		...prev,
		...next,
		status: isStepSucceeded(prev.status) ? prev.status : next.status,
		durationMs: staleRunning
			? prev.durationMs
			: (next.durationMs ?? prev.durationMs),
		text: staleRunning ? prev.text : (next.text ?? prev.text),
		safeArgs: staleRunning ? prev.safeArgs : (next.safeArgs ?? prev.safeArgs),
	};
	if (
		merged.status === prev.status &&
		merged.durationMs === prev.durationMs &&
		stepLabel(merged) === stepLabel(prev)
	)
		return steps;
	const out = [...steps];
	out[idx] = merged;
	return out;
}
