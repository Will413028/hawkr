import { readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { keywordUrlValue } from "./filters";

const ROOT = fileURLToPath(new URL("../../..", import.meta.url));

describe("keywordUrlValue", () => {
	it("純空白（含 tab／全形空白以外的空白字元）一律當成沒搜尋", () => {
		expect(keywordUrlValue("   ")).toBeNull();
		expect(keywordUrlValue("\t\n ")).toBeNull();
		expect(keywordUrlValue("")).toBeNull();
	});

	it("有內容時去掉前後空白再寫進網址", () => {
		expect(keywordUrlValue("  O005001417 ")).toBe("O005001417");
		expect(keywordUrlValue("梨山")).toBe("梨山");
	});

	it("中間的空白保留（品名可能真的含空白）", () => {
		expect(keywordUrlValue(" 高山 蜜梨 ")).toBe("高山 蜜梨");
	});
});

describe("DelegatedOrdersPage 的 debounce 寫入", () => {
	it("寫進網址前先經過 keywordUrlValue", () => {
		const source = readFileSync(
			join(
				ROOT,
				"features/delegated-operations/orders/DelegatedOrdersPage.tsx",
			),
			"utf8",
		);
		expect(source).toContain("const next = keywordUrlValue(keywordDraft)");
		expect(source).not.toContain("setKeyword(keywordDraft || null)");
	});
});
