import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

const PAGE = join(
	import.meta.dirname,
	"..",
	"..",
	"..",
	"..",
	"features/seller-center/invoices/receipt-authorization/ReceiptAuthPage.tsx",
);
const src = readFileSync(PAGE, "utf8");

describe("ReceiptAuthPage 的核定／審核中文案", () => {
	it("對照組：讀到的是 S05 那一頁", () => {
		expect(src).toContain("export function ReceiptAuthPage");
	});

	it("用 approvedAt 分辨已核定與審核進行中", () => {
		expect(src).toContain("const approved = Boolean(authorization.approvedAt)");
	});

	it("副標不得無條件宣稱「已核定」", () => {
		expect(src).not.toMatch(/subtitle="[^"]*核定/);
		expect(src).toContain("稅務身分審核中");
	});

	it("核定狀態 Chip 有第三態「審核中」，不是只有已核定與已失效", () => {
		expect(src).toContain('"審核中"');
		expect(src).toContain('"已核定免用統一發票"');
	});
});
