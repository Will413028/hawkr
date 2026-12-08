import { describe, expect, it } from "vitest";
import { formatReviewDate } from "../formatReviewDate";

const CROSS_MIDNIGHT_ISO = "2026-07-30T16:30:00Z";
const SAME_DAY_ISO = "2026-07-30T02:00:00Z";

describe("反向驗證：舊寫法（locale + runtime 時區）確實會飄", () => {
	it("同一個 instant 在 UTC 與 Asia/Taipei 產出不同日期文字", () => {
		const instant = new Date(CROSS_MIDNIGHT_ISO);
		const asUtc = new Intl.DateTimeFormat("zh-TW", {
			timeZone: "UTC",
		}).format(instant);
		const asTaipei = new Intl.DateTimeFormat("zh-TW", {
			timeZone: "Asia/Taipei",
		}).format(instant);

		expect(asUtc).not.toBe(asTaipei);
	});
});

describe("formatReviewDate", () => {
	it("跨日窗口固定回傳台北當日（不隨 runtime 時區改變）", () => {
		expect(formatReviewDate(CROSS_MIDNIGHT_ISO)).toBe("2026/07/31");
	});

	it("同日窗口回傳同一天", () => {
		expect(formatReviewDate(SAME_DAY_ISO)).toBe("2026/07/30");
	});

	it("以 UTC 欄位計算，因此不呼叫任何 local-time getter", () => {
		const iso = CROSS_MIDNIGHT_ISO;
		const ms = new Date(iso).getTime();
		const dateObject = new Date(iso);

		expect(formatReviewDate(iso)).toBe("2026/07/31");
		expect(formatReviewDate(ms)).toBe("2026/07/31");
		expect(formatReviewDate(dateObject)).toBe("2026/07/31");
	});

	it("補零到兩位，對齊 repo 既有 YYYY/MM/DD 呈現", () => {
		expect(formatReviewDate("2026-01-05T00:00:00Z")).toBe("2026/01/05");
	});

	it("台北時間的月／年邊界不會被偏移算錯", () => {
		expect(formatReviewDate("2025-12-31T16:00:00Z")).toBe("2026/01/01");
		expect(formatReviewDate("2026-01-31T16:00:00Z")).toBe("2026/02/01");
	});

	it("空值與不可解析輸入回傳空字串（不渲染 Invalid Date）", () => {
		expect(formatReviewDate(undefined)).toBe("");
		expect(formatReviewDate(null)).toBe("");
		expect(formatReviewDate("")).toBe("");
		expect(formatReviewDate("not-a-date")).toBe("");
	});
});
