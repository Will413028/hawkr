import { describe, expect, it } from "vitest";
import { sectionsSentence } from "./DelegatedDashboardPage";

describe("sectionsSentence", () => {
	it("三塊全開時講三支，並列出是哪三支", () => {
		const text = sectionsSentence(["訂單", "商品", "動態"]);
		expect(text).toContain("三支");
		expect(text).toContain("訂單、商品、動態");
	});

	it("只核發商品讀取時不得再宣稱三支", () => {
		const text = sectionsSentence(["商品"]);
		expect(text).toContain("一支");
		expect(text).not.toContain("三支");
		expect(text).not.toContain("兩支");
		expect(text).toContain("商品");
		expect(text).not.toContain("訂單");
		expect(text).not.toContain("動態");
	});

	it("兩塊時講兩支", () => {
		const text = sectionsSentence(["訂單", "動態"]);
		expect(text).toContain("兩支");
		expect(text).toContain("訂單、動態");
	});

	it("零塊時回空字串", () => {
		expect(sectionsSentence([])).toBe("");
	});
});
