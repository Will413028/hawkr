import { describe, expect, it } from "vitest";
import { InvoiceComplaintStatus } from "@/lib/codemeta/generated";
import {
	complaintActionErrorKind,
	complaintActionFieldRule,
	complaintActions,
	foldInvoiceComplaintStatus,
} from "./complaintStatus";

describe("申訴案件狀態的折疊表", () => {
	it("七個定版值都有自己的分支（不落 default）", () => {
		for (const status of Object.values(InvoiceComplaintStatus)) {
			expect(foldInvoiceComplaintStatus(status).unknown).toBe(false);
		}
	});

	it("後端加了第八個狀態時落 default 顯示處理中，不是白畫面", () => {
		const unknown = foldInvoiceComplaintStatus("AWAITING_SELLER");
		expect(unknown.unknown).toBe(true);
		expect(unknown.title).toBeTruthy();
		expect(unknown.body).toBeTruthy();
		expect(unknown.tone).toBe("info");
		expect(unknown.showCountdown).toBe(false);
	});

	it("OVERDUE 與 OPEN 是兩句不同的話", () => {
		const open = foldInvoiceComplaintStatus(InvoiceComplaintStatus.OPEN);
		const overdue = foldInvoiceComplaintStatus(InvoiceComplaintStatus.OVERDUE);
		expect(overdue.title).not.toBe(open.title);
		expect(overdue.body).not.toBe(open.body);
		expect(overdue.title + overdue.body).not.toContain("違規");
	});

	it("已解決與判定違規對買家是同一件事，且不出現「違規」二字", () => {
		const resolved = foldInvoiceComplaintStatus(
			InvoiceComplaintStatus.RESOLVED,
		);
		const violation = foldInvoiceComplaintStatus(
			InvoiceComplaintStatus.VIOLATION_CONFIRMED,
		);
		expect(violation).toEqual(resolved);
		expect(violation.title + violation.body).not.toContain("違規");
	});

	it("只有等待中的三態顯示倒數，已結案不顯示", () => {
		const withCountdown = Object.values(InvoiceComplaintStatus).filter(
			(status) => foldInvoiceComplaintStatus(status).showCountdown,
		);
		expect(new Set(withCountdown)).toEqual(
			new Set([
				InvoiceComplaintStatus.OPEN,
				InvoiceComplaintStatus.OVERDUE,
				InvoiceComplaintStatus.SELLER_RESPONDED,
			]),
		);
	});
});

describe("申訴的三顆動作鍵", () => {
	const past = "2026-08-01T00:00:00Z";
	const future = "2099-01-01T00:00:00Z";
	const now = Date.parse("2026-08-30T00:00:00Z");

	it("撤回只在三個等待中的狀態出現，重開只在已解決出現", () => {
		const withdrawable = Object.values(InvoiceComplaintStatus).filter(
			(s) => complaintActions(s, "0", past, now).canWithdraw,
		);
		expect(new Set(withdrawable)).toEqual(
			new Set([
				InvoiceComplaintStatus.OPEN,
				InvoiceComplaintStatus.OVERDUE,
				InvoiceComplaintStatus.SELLER_RESPONDED,
			]),
		);
		const reopenable = Object.values(InvoiceComplaintStatus).filter(
			(s) => complaintActions(s, "0", past, now).showReopen,
		);
		expect(reopenable).toEqual([InvoiceComplaintStatus.RESOLVED]);
	});

	it("「這樣沒有解決」只在賣家已回覆時出現", () => {
		const rejectable = Object.values(InvoiceComplaintStatus).filter(
			(s) => complaintActions(s, "0", past, now).canReject,
		);
		expect(rejectable).toEqual([InvoiceComplaintStatus.SELLER_RESPONDED]);
	});

	it("冷卻未到：按鈕仍然出現但不可按", () => {
		const a = complaintActions(
			InvoiceComplaintStatus.RESOLVED,
			"1",
			future,
			now,
		);
		expect(a.showReopen).toBe(true);
		expect(a.canReopen).toBe(false);
		expect(a.reopenExhausted).toBe(false);
	});

	it("已達 2 次上限：不可按，且與冷卻是兩種不同的說明", () => {
		const a = complaintActions(InvoiceComplaintStatus.RESOLVED, "2", past, now);
		expect(a.canReopen).toBe(false);
		expect(a.reopenExhausted).toBe(true);
	});

	it("reopenAllowedAfter 為空字串時不可重開（不是「隨時可以」）", () => {
		expect(
			complaintActions(InvoiceComplaintStatus.RESOLVED, "0", "", now).canReopen,
		).toBe(false);
	});

	it("reopenCount 是數字字串：空字串當 0，不當成 NaN 也不當成已用盡", () => {
		const a = complaintActions(InvoiceComplaintStatus.RESOLVED, "", past, now);
		expect(a.reopenExhausted).toBe(false);
		expect(a.canReopen).toBe(true);
	});

	it("沒有重開邊（reopenAllowedAfter 空）時整顆重開鍵不渲染，不是渲染成 disabled", () => {
		const terminal = complaintActions(
			InvoiceComplaintStatus.RESOLVED,
			"0",
			"",
			now,
		);
		expect(terminal.showReopen).toBe(false);
		expect(terminal.canReopen).toBe(false);
	});

	it("真正的 RESOLVED 一律帶得到 reopenAllowedAfter ⇒ 加上這條判斷不改變既有行為", () => {
		expect(
			complaintActions(InvoiceComplaintStatus.RESOLVED, "0", future, now)
				.showReopen,
		).toBe(true);
		expect(
			complaintActions(InvoiceComplaintStatus.RESOLVED, "0", past, now)
				.showReopen,
		).toBe(true);
	});
});

describe("三支動作端點的輸入欄規則", () => {
	it("63 必填、65 選填、64 根本沒有輸入欄", () => {
		expect(complaintActionFieldRule("reject")).toEqual({
			hasField: true,
			required: true,
		});
		expect(complaintActionFieldRule("reopen")).toEqual({
			hasField: true,
			required: false,
		});
		expect(complaintActionFieldRule("withdraw")).toEqual({
			hasField: false,
			required: false,
		});
	});

	it("只有 63 是必填——三者不可共用同一條規則", () => {
		const required = (["reject", "withdraw", "reopen"] as const).filter(
			(kind) => complaintActionFieldRule(kind).required,
		);
		expect(required).toEqual(["reject"]);
	});
});

describe("三支動作端點的錯誤分流", () => {
	it("9322 用申訴語境的自有文案，9336 才直接用後端 message", () => {
		expect(complaintActionErrorKind(9322)).toBe("versionConflict");
		expect(complaintActionErrorKind(9336)).toBe("backendMessage");
		expect(complaintActionErrorKind(9322)).not.toBe(
			complaintActionErrorKind(9336),
		);
	});

	it("9309（Tier A）有自己的分支，不會混進通用錯誤", () => {
		expect(complaintActionErrorKind(9309)).toBe("notFound");
	});

	it("只有 9350 走換鍵的那一支", () => {
		expect(complaintActionErrorKind(9350)).toBe("idempotencyMismatch");
		for (const code of [0, 500, 9301, 9310, 9311, 9322, 9336]) {
			expect(complaintActionErrorKind(code)).not.toBe("idempotencyMismatch");
		}
	});

	it("未知碼落 generic，不落 backendMessage（那會把內部訊息漏給買家）", () => {
		expect(complaintActionErrorKind(9999)).toBe("generic");
	});
});
