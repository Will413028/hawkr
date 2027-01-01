import { StepStatus } from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import { describe, expect, it } from "vitest";
import { uiTextFor } from "@/lib/i18n/ui-text";
import {
	type AgentActivityEvent,
	activityLabel,
	activityStatusLabel,
	groupActivityRows,
	lastRunningActivity,
	mergeLiveActivity,
} from "./activity";

describe("activityLabel", () => {
	it("entry snapshot 顯示通用佔位文字", () => {
		expect(
			activityLabel({
				rowId: "1",
				code: "EXTRACT_SLOTS",
				label: "",
				status: StepStatus.RUNNING,
				text: "",
			}),
		).toBe("處理中…");
	});

	it("completion snapshot 直接顯示模型文字", () => {
		expect(
			activityLabel({
				rowId: "1",
				code: "EXTRACT_SLOTS",
				label: "",
				status: StepStatus.SUCCEEDED,
				text: "抓到你要的帆布袋",
			}),
		).toBe("抓到你要的帆布袋");
	});

	it("超長文字在展示層截斷", () => {
		const longText = "字".repeat(100);
		expect(
			activityLabel({
				rowId: "1",
				code: "EXTRACT_SLOTS",
				label: "",
				status: StepStatus.SUCCEEDED,
				text: longText,
			}),
		).toBe(`${"字".repeat(80)}…`);
	});

	it("截斷不得切壞 surrogate pair（emoji 剛好落在第 80 個字元邊界）", () => {
		const emoji = "\u{1F600}";
		const text = `${"字".repeat(79)}${emoji}${"字".repeat(20)}`;
		expect(
			activityLabel({
				rowId: "1",
				code: "EXTRACT_SLOTS",
				label: "",
				status: StepStatus.SUCCEEDED,
				text,
			}),
		).toBe(`${"字".repeat(79)}${emoji}…`);
	});
});

describe("T23 候選搜尋 rail 的列（無 narrator，text 恆空）", () => {
	it("text 空但 label 有值時顯示 label，不是「處理中…」", () => {
		expect(
			activityLabel({
				rowId: "1",
				code: "SEARCH_CANDIDATES",
				label: "搜尋候選供應商",
				status: StepStatus.SUCCEEDED,
				text: "",
			}),
		).toBe("搜尋候選供應商");
	});
});

describe("activityStatusLabel", () => {
	const ut = uiTextFor("zh-TW");

	it("涵蓋設計稿 01 畫出來的三種狀態", () => {
		expect(activityStatusLabel(ut, StepStatus.PENDING)).toBe("等待中");
		expect(activityStatusLabel(ut, StepStatus.RUNNING)).toBe("進行中");
		expect(activityStatusLabel(ut, StepStatus.SUCCEEDED)).toBe("已完成");
	});

	it("值域裡其餘四個狀態都有文案，沒有一個會顯示空白", () => {
		for (const status of [
			StepStatus.WAITING_FOR_INPUT,
			StepStatus.FAILED,
			StepStatus.SKIPPED,
			StepStatus.CANCELLED,
		]) {
			expect(activityStatusLabel(ut, status)).toBeTruthy();
		}
	});
});

function row(
	over: Partial<AgentActivityEvent> & Pick<AgentActivityEvent, "rowId">,
): AgentActivityEvent {
	return {
		code: "SEARCH_CANDIDATES",
		label: "搜尋候選供應商",
		status: StepStatus.RUNNING,
		text: "",
		...over,
	};
}

describe("groupActivityRows", () => {
	it("子列收進父列底下，top-level 維持抵達順序", () => {
		const grouped = groupActivityRows([
			row({ rowId: "9001", label: "搜尋候選供應商" }),
			row({ rowId: "9002", label: "翻平台上的賣家", parentRowId: "9001" }),
			row({ rowId: "9003", label: "找平台外的業者", parentRowId: "9001" }),
			row({
				rowId: "9004",
				label: "整理成給你的建議",
				status: StepStatus.PENDING,
			}),
		]);

		expect(grouped.map((r) => r.rowId)).toEqual(["9001", "9004"]);
		expect(grouped[0].children.map((c) => c.rowId)).toEqual(["9002", "9003"]);
		expect(grouped[1].children).toEqual([]);
	});

	it("父列還沒抵達的子列升級成 top-level，不靜默丟掉", () => {
		const grouped = groupActivityRows([
			row({ rowId: "9002", label: "翻平台上的賣家", parentRowId: "9001" }),
		]);

		expect(grouped.map((r) => r.rowId)).toEqual(["9002"]);
	});

	it("升級成 top-level 的子列留在它抵達的位置，不被推到最後面", () => {
		const grouped = groupActivityRows([
			row({ rowId: "8999", label: "找平台外的業者", parentRowId: "8000" }),
			row({ rowId: "9001", label: "搜尋候選供應商" }),
		]);

		expect(grouped.map((r) => r.rowId)).toEqual(["8999", "9001"]);
	});

	it("只支援一層：掛在子列底下的孫列升級成 top-level，不做第二層縮排", () => {
		const grouped = groupActivityRows([
			row({ rowId: "9001" }),
			row({ rowId: "9002", parentRowId: "9001" }),
			row({ rowId: "9003", parentRowId: "9002" }),
		]);

		expect(grouped.map((r) => r.rowId)).toEqual(["9001", "9003"]);
		expect(grouped[0].children.map((c) => c.rowId)).toEqual(["9002"]);
	});
});

describe("mergeLiveActivity", () => {
	const base: AgentActivityEvent = {
		rowId: "9001",
		code: "SEARCH_CANDIDATES",
		label: "搜尋候選供應商",
		status: StepStatus.PENDING,
		text: "",
	};

	it("同一個 rowId 就地覆寫，不長成第二列", () => {
		const merged = mergeLiveActivity([base], {
			...base,
			status: StepStatus.RUNNING,
		});
		expect(merged).toHaveLength(1);
		expect(merged[0].status).toBe(StepStatus.RUNNING);
	});

	it("新的 rowId 依抵達順序附加在後面", () => {
		const merged = mergeLiveActivity([base], {
			...base,
			rowId: "9002",
			code: "SEARCH_PLATFORM",
		});
		expect(merged.map((e) => e.rowId)).toEqual(["9001", "9002"]);
	});

	it("空 text 的 entry 事件不得覆蓋已顯示的完成敘述（reconnect replay 防呆）", () => {
		const completed = { ...base, text: "已找到 12 家" };
		const events = [completed];
		const merged = mergeLiveActivity(events, { ...base, text: "" });
		expect(merged[0].text).toBe("已找到 12 家");
		expect(merged).toBe(events);
	});
});

describe("lastRunningActivity", () => {
	const rows: AgentActivityEvent[] = [
		{
			rowId: "9001",
			code: "SEARCH_CANDIDATES",
			label: "搜尋候選供應商",
			status: StepStatus.RUNNING,
			text: "",
		},
		{
			rowId: "9002",
			code: "SEARCH_PLATFORM",
			label: "翻平台上的賣家",
			status: StepStatus.RUNNING,
			text: "",
		},
		{
			rowId: "9004",
			code: "SUMMARIZE",
			label: "整理成給你的建議",
			status: StepStatus.PENDING,
			text: "",
		},
	];

	it("取最後一個 RUNNING 的列，不是最後抵達的列", () => {
		expect(lastRunningActivity(rows)?.code).toBe("SEARCH_PLATFORM");
	});

	it("沒有任何 RUNNING 時回 null", () => {
		expect(
			lastRunningActivity(
				rows.map((r) => ({ ...r, status: StepStatus.SUCCEEDED })),
			),
		).toBeNull();
	});

	it("空清單回 null", () => {
		expect(lastRunningActivity([])).toBeNull();
	});
});

describe("mergeLiveActivity 對沒有 narrator 的列", () => {
	it("text 恆空的列仍能依序推進 PENDING → RUNNING → SUCCEEDED", () => {
		const base = {
			rowId: "9002",
			code: "SEARCH_PLATFORM",
			label: "翻平台上的賣家",
			text: "",
		} as const;

		let rows = mergeLiveActivity([], { ...base, status: StepStatus.PENDING });
		rows = mergeLiveActivity(rows, { ...base, status: StepStatus.RUNNING });
		rows = mergeLiveActivity(rows, {
			...base,
			status: StepStatus.SUCCEEDED,
			count: "12",
		});

		expect(rows).toHaveLength(1);
		expect(rows[0].status).toBe(StepStatus.SUCCEEDED);
		expect(rows[0].count).toBe("12");
	});
});
