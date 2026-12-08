import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { SlaCountdown } from "./SlaCountdown";

describe("SlaCountdown", () => {
	it("掛 aria-live=polite，且倒數文字在 DOM 裡（不是只有顏色）", () => {
		const markup = renderToStaticMarkup(
			createElement(SlaCountdown, {
				remainingBusinessDays: "2",
				overdueBusinessDays: "",
			}),
		);
		expect(markup).toContain('aria-live="polite"');
		expect(markup).toContain("剩餘 2 個工作天");
	});

	it("後端算不出來時顯示「處理期限計算中」，不是空白也不是 NaN", () => {
		const markup = renderToStaticMarkup(
			createElement(SlaCountdown, {
				remainingBusinessDays: "",
				overdueBusinessDays: "",
			}),
		);
		expect(markup).toContain("處理期限計算中");
		expect(markup).not.toContain("NaN");
	});

	it("逾期顯示正數天數，不顯示負號", () => {
		const markup = renderToStaticMarkup(
			createElement(SlaCountdown, {
				remainingBusinessDays: "-3",
				overdueBusinessDays: "3",
			}),
		);
		expect(markup).toContain("已逾期 3 個工作天");
	});
});
