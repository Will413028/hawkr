import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

const section = readFileSync(
	join(process.cwd(), "features/invoices/order/OrderInvoiceSection.tsx"),
	"utf8",
);
const repo = readFileSync(
	join(process.cwd(), "lib/invoices/buyer-repo.ts"),
	"utf8",
);

describe("B04 修改申請的持久可見性", () => {
	it("端點 12 有呼叫端（零呼叫端＝未交付）", () => {
		expect(section).toMatch(/fetchInvoiceCorrection\(/);
	});

	it("correction id 取自端點 8 的 latestCorrectionId，不是前端自己記的 state", () => {
		expect(section).toMatch(/invoice\?\.latestCorrectionId/);
		expect(repo).toMatch(/latestCorrectionId: str\(data\.latestCorrectionId\)/);
	});

	it("婉拒理由走與 Dialog 相同的文案函式（兩份拼字必然漂移）", () => {
		expect(section).toMatch(/correctionResultNotice\(latestCorrection\)/);
	});
});
