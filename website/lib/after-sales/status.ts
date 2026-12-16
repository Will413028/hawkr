import { AfterSaleAppealState } from "@/lib/codemeta/generated";
import {
	AFTER_SALE_STATUS,
	type AfterSaleCase,
	type AfterSaleGroup,
	type AfterSaleReturnLogistics,
	type AfterSaleTone,
} from "./types";

export const AFTER_SALE_STATUS_LABEL: Record<string, string> = {
	"0": "待處理",
	"20": "待退貨",
	"25": "退貨運送中",
	"26": "超商待取",
	"27": "退貨已送達",
	"28": "退貨失敗",
	"30": "已收退貨",
	"33": "待寄回逾時自動關案",
	"40": "退款處理中",
	"50": "已結案",
	"60": "已拒絕",
	"70": "已取消",
};

export const REFUND_TASK_STATUS_LABEL: Record<string, string> = {
	"0": "待處理",
	"10": "退款處理中",
	"20": "退款完成",
	"30": "退款失敗",
	"40": "需人工處理",
};

export function arbitrationOutcomeLabel(outcome: string): string {
	const byNumber: Record<string, string> = {
		"1": "全額退款",
		"2": "部分退款",
		"3": "駁回申訴",
	};
	const byName: Record<string, string> = {
		FULL_REFUND: "全額退款",
		PARTIAL_REFUND: "部分退款",
		REJECT_APPEAL: "駁回申訴",
	};
	return byName[outcome] ?? byNumber[outcome] ?? outcome;
}

export function arbitrationEventLabel(eventType: string): string {
	const byNumber: Record<string, string> = {
		"1": "申訴提交",
		"2": "平台裁決",
	};
	const byName: Record<string, string> = {
		APPEAL_SUBMITTED: "申訴提交",
		DECISION_MADE: "平台裁決",
	};
	return byName[eventType] ?? byNumber[eventType] ?? eventType;
}

export function afterSaleStatusLabel(status: string): string {
	return AFTER_SALE_STATUS_LABEL[status] ?? "售後處理中";
}

const RETURN_LOGISTICS_STATUS_LABEL: Record<string, string> = {
	"20": "待寄回",
	"25": "退貨運送中",
	"26": "超商待取",
	"27": "退貨已送達",
	"28": "退貨失敗",
	"30": "已收退貨",
	RETURN_PENDING: "待寄回",
	RETURN_SHIPPING: "退貨運送中",
	RETURN_AT_STORE: "超商待取",
	RETURN_DELIVERED: "退貨已送達",
	RETURN_FAILED: "退貨失敗",
	RETURN_RECEIVED: "已收退貨",
};

export function returnLogisticsStatusLabel(
	caseStatus: string,
	logistics?: Pick<AfterSaleReturnLogistics, "shipmentStatus"> | null,
): string | undefined {
	if (caseStatus === AFTER_SALE_STATUS.RETURN_FAILED) return "退貨失敗";
	const raw = logistics?.shipmentStatus?.trim();
	if (!raw) return undefined;
	return RETURN_LOGISTICS_STATUS_LABEL[raw] ?? raw;
}

const STATUS_TONE: Record<string, AfterSaleTone> = {
	"0": "warning",
	"20": "info",
	"25": "info",
	"26": "info",
	"27": "warning",
	"28": "danger",
	"30": "warning",
	"33": "muted",
	"40": "warning",
	"50": "success",
	"60": "danger",
	"70": "muted",
};

export function afterSaleTone(status: string): AfterSaleTone {
	return STATUS_TONE[status] ?? "muted";
}

const SELLER_ACTION_STATUSES = new Set([
	AFTER_SALE_STATUS.PENDING,
	AFTER_SALE_STATUS.RETURN_DELIVERED,
	AFTER_SALE_STATUS.RETURN_RECEIVED,
]);

export function afterSaleNeedsSeller(c: AfterSaleCase | undefined): boolean {
	if (!c) return false;
	if (afterSaleIsUnderAppeal(c.appealState)) return false;
	return SELLER_ACTION_STATUSES.has(c.status as never);
}

const TERMINAL_STATUSES = new Set([
	AFTER_SALE_STATUS.CLOSED,
	AFTER_SALE_STATUS.REJECTED,
	AFTER_SALE_STATUS.CANCELLED,
	AFTER_SALE_STATUS.AUTO_COMPLETED_RETURN_PENDING_TIMEOUT,
]);

export function afterSaleIsTerminal(c: AfterSaleCase): boolean {
	if (afterSaleIsUnderAppeal(c.appealState)) return false;
	return TERMINAL_STATUSES.has(c.status as never);
}

const APPEAL_STATE_PENDING: ReadonlySet<string> = new Set([
	AfterSaleAppealState.APPEALED,
	AfterSaleAppealState.INVESTIGATING,
]);

export function afterSaleIsUnderAppeal(
	appealState: string | undefined,
): boolean {
	return appealState !== undefined && APPEAL_STATE_PENDING.has(appealState);
}

export function afterSaleIsAppealResolved(
	appealState: string | undefined,
): boolean {
	return appealState === AfterSaleAppealState.RESOLVED;
}

export function afterSaleIsAppealLocked(
	appealState: string | undefined,
): boolean {
	return Boolean(appealState) && appealState !== AfterSaleAppealState.NONE;
}

export function afterSaleCanCancel(
	status: string,
	appealState: string | undefined,
): boolean {
	return (
		!afterSaleIsAppealLocked(appealState) &&
		status === AFTER_SALE_STATUS.PENDING
	);
}

export function afterSaleCanAppeal(
	canAppeal: boolean | undefined,
	appealState: string | undefined,
): boolean {
	return Boolean(canAppeal) && !afterSaleIsAppealLocked(appealState);
}

export function afterSaleCanSupplement(
	status: string,
	appealState: string | undefined,
): boolean {
	return (
		!afterSaleIsAppealLocked(appealState) &&
		(status === AFTER_SALE_STATUS.PENDING ||
			status === AFTER_SALE_STATUS.RETURN_PENDING)
	);
}

export function afterSaleCanResolve(
	status: string,
	appealState: string | undefined,
): boolean {
	return (
		!afterSaleIsAppealLocked(appealState) &&
		status === AFTER_SALE_STATUS.PENDING
	);
}

export function afterSaleCanConfirmReceipt(
	status: string,
	appealState: string | undefined,
): boolean {
	return (
		!afterSaleIsAppealLocked(appealState) &&
		(status === AFTER_SALE_STATUS.RETURN_RECEIVED ||
			status === AFTER_SALE_STATUS.RETURN_DELIVERED)
	);
}

export const AFTER_SALE_APPEAL_LABEL = "申訴仲裁中";
export const AFTER_SALE_APPEAL_NEXT_STEP = "等待平台裁決";

export function afterSaleDisplayLabel(
	status: string,
	appealState: string | undefined,
): string {
	if (afterSaleIsUnderAppeal(appealState)) return AFTER_SALE_APPEAL_LABEL;
	return afterSaleStatusLabel(status);
}

export function afterSaleDisplayTone(
	status: string,
	appealState: string | undefined,
): AfterSaleTone {
	if (afterSaleIsUnderAppeal(appealState)) return "warning";
	return afterSaleTone(status);
}

export function afterSaleGroupOf(
	c: AfterSaleCase,
): Exclude<AfterSaleGroup, "all"> {
	if (afterSaleIsUnderAppeal(c.appealState)) return "pending";
	if (SELLER_ACTION_STATUSES.has(c.status as never)) return "pending";
	if (
		c.status === AFTER_SALE_STATUS.RETURN_PENDING ||
		c.status === AFTER_SALE_STATUS.RETURN_SHIPPING ||
		c.status === AFTER_SALE_STATUS.RETURN_AT_STORE ||
		c.status === AFTER_SALE_STATUS.RETURN_FAILED
	) {
		return "returning";
	}
	if (c.status === AFTER_SALE_STATUS.REFUNDING) return "refunding";
	return "closed";
}

export function afterSaleNarrative(status: string): string {
	switch (status) {
		case AFTER_SALE_STATUS.PENDING:
			return "等待賣家審核售後申請。";
		case AFTER_SALE_STATUS.RETURN_PENDING:
			return "賣家已同意退貨，請依退貨指示將商品寄回。";
		case AFTER_SALE_STATUS.RETURN_SHIPPING:
			return "退貨包裹運送中，等待賣家收貨驗收。";
		case AFTER_SALE_STATUS.RETURN_AT_STORE:
			return "退貨已送達超商，等待物流取件（請於期限內完成寄件）。";
		case AFTER_SALE_STATUS.RETURN_DELIVERED:
			return "退貨已送達賣家，等待賣家確認收貨（逾時將自動確認）。";
		case AFTER_SALE_STATUS.RETURN_FAILED:
			return "退貨物流失敗，請查看失敗原因並聯絡客服或重新安排退貨。";
		case AFTER_SALE_STATUS.RETURN_RECEIVED:
			return "賣家已收到退貨，正在驗貨確認退款金額。";
		case AFTER_SALE_STATUS.AUTO_COMPLETED_RETURN_PENDING_TIMEOUT:
			return "逾時未寄回退貨商品，退款資格已解除；若有特殊情況可於申訴期內提出申訴。";
		case AFTER_SALE_STATUS.REFUNDING:
			return "退款處理中，款項將原路退回或依退款資訊撥款。";
		case AFTER_SALE_STATUS.CLOSED:
			return "售後案件已結案。";
		case AFTER_SALE_STATUS.REJECTED:
			return "賣家已拒絕本次售後，你可以提出申訴。";
		case AFTER_SALE_STATUS.CANCELLED:
			return "售後申請已取消。";
		default:
			return "售後處理中。";
	}
}

export type AfterSaleStepState = "done" | "current" | "upcoming" | "failed";

export interface AfterSaleStep {
	key: string;
	label: string;
	state: AfterSaleStepState;
}

const STEP_LABELS = ["售後申請", "賣家審核", "退貨 / 退款", "完成"] as const;

export function afterSaleSteps(status: string): AfterSaleStep[] {
	const order = ["申請", "審核", "退貨退款", "完成"];
	let activeIdx: number;
	let terminalFailed = false;
	switch (status) {
		case AFTER_SALE_STATUS.PENDING:
			activeIdx = 1;
			break;
		case AFTER_SALE_STATUS.RETURN_PENDING:
		case AFTER_SALE_STATUS.RETURN_SHIPPING:
		case AFTER_SALE_STATUS.RETURN_AT_STORE:
		case AFTER_SALE_STATUS.RETURN_DELIVERED:
		case AFTER_SALE_STATUS.RETURN_FAILED:
		case AFTER_SALE_STATUS.RETURN_RECEIVED:
		case AFTER_SALE_STATUS.REFUNDING:
			activeIdx = 2;
			break;
		case AFTER_SALE_STATUS.CLOSED:
			activeIdx = 3;
			break;
		case AFTER_SALE_STATUS.REJECTED:
		case AFTER_SALE_STATUS.CANCELLED:
			activeIdx = 3;
			terminalFailed = true;
			break;
		default:
			activeIdx = 0;
	}
	return order.map((_, i) => {
		let state: AfterSaleStepState;
		if (terminalFailed && i === activeIdx) state = "failed";
		else if (i < activeIdx) state = "done";
		else if (i === activeIdx)
			state = status === AFTER_SALE_STATUS.CLOSED ? "done" : "current";
		else state = "upcoming";
		return { key: order[i], label: STEP_LABELS[i], state };
	});
}

const EXCLUDED_FROM_LOOKUP = new Set([
	AFTER_SALE_STATUS.REJECTED,
	AFTER_SALE_STATUS.CANCELLED,
]);

export function buildAfterSaleLookup(
	cases: ReadonlyArray<AfterSaleCase>,
): Map<string, AfterSaleCase> {
	const map = new Map<string, AfterSaleCase>();
	for (const c of cases) {
		if (!c.orderNo) continue;
		if (
			EXCLUDED_FROM_LOOKUP.has(c.status as never) &&
			!afterSaleIsUnderAppeal(c.appealState)
		) {
			continue;
		}
		const existing = map.get(c.orderNo);
		if (!existing || (c.createdAt ?? "") > (existing.createdAt ?? "")) {
			map.set(c.orderNo, c);
		}
	}
	return map;
}
