import { readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const ROOT = fileURLToPath(new URL("../../..", import.meta.url));
const EDIT =
	"features/delegated-operations/products/DelegatedProductEditPage.tsx";
const CREATE =
	"features/delegated-operations/products/DelegatedProductCreatePage.tsx";

function read(file: string): string {
	return readFileSync(join(ROOT, file), "utf8");
}

function elements(source: string, name: string): string[] {
	return [
		...source.matchAll(new RegExp(`<${name}[\\s\\S]*?\\n\\s*/>`, "g")),
	].map((m) => m[0]);
}

const edit = read(EDIT);
const create = read(CREATE);

describe("編輯頁：分類已開放編輯，且仍受 capability 約束", () => {
	it("鑑別力：解析真的抓得到元素（抓不到的話底下每一條都會空過）", () => {
		expect(elements(edit, "Dropdown")).toHaveLength(3);
	});

	it("三個分類下拉全部掛 !editable", () => {
		for (const tag of elements(edit, "Dropdown")) {
			expect(tag).toContain("!editable");
		}
	});
});

describe("建立頁與編輯頁的面一致", () => {
	it("兩頁的區塊標題都是「分類與產地」", () => {
		expect(edit).toContain("<h2>分類與產地</h2>");
		expect(create).toContain("<h2>分類與產地</h2>");
	});

	it("兩頁都有三層分類下拉", () => {
		expect(
			elements(create, "Dropdown").filter((t) => t.includes("分類")),
		).toHaveLength(3);
		expect(elements(edit, "Dropdown")).toHaveLength(3);
	});

	it("兩頁的分類選項走同一個共用 mapper，不各自寫一份", () => {
		for (const [file, text] of [
			[EDIT, edit],
			[CREATE, create],
		] as const) {
			expect(text, file).toContain("categoryDropdownItems");
			expect(text, file).not.toContain(
				"nodes.map((node) => ({ value: String(node.id)",
			);
		}
	});
});
