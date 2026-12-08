import { readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const ROOT = fileURLToPath(new URL("../../..", import.meta.url));
const CREATE_PAGE =
	"features/delegated-operations/products/DelegatedProductCreatePage.tsx";

function read(file: string): string {
	return readFileSync(join(ROOT, file), "utf8");
}

const rendered = read(CREATE_PAGE);

const FORBIDDEN = ["product-service", "後端"];

describe("代行建立商品頁：管理員可見文案", () => {
	it("讀到的是含 JSX 文字的頁面（否則底下每一條都會空過）", () => {
		expect(rendered).toContain("發布狀態");
		expect(rendered).toContain("重量與長寬高");
	});

	for (const token of FORBIDDEN) {
		it(`畫面文案不出現「${token}」`, () => {
			expect(rendered).not.toContain(token);
		});
	}

	it("規則本身沒有被刪掉，只是換成業務語言", () => {
		expect(rendered).toContain("必須大於 0");
	});
});

describe("代行建立商品頁：兩條路徑都要顯性", () => {
	it("兩顆按鈕的文字都在 JSX 裡（不是只寫在文案或註解）", () => {
		expect(rendered).toContain("儲存，暫不上架");
		expect(rendered).toContain("儲存並上架");
	});

	it("「暫不上架」是主要按鈕，「並上架」是次要", () => {
		const publish = rendered.lastIndexOf("儲存並上架");
		expect(publish).toBeGreaterThan(-1);
		const publishButton = rendered.slice(
			rendered.lastIndexOf("<Button", publish),
			publish,
		);
		expect(publishButton).toContain('variant="bordered"');

		const draft = rendered.lastIndexOf("儲存，暫不上架");
		expect(draft).toBeGreaterThan(-1);
		const draftButton = rendered.slice(
			rendered.lastIndexOf("<Button", draft),
			draft,
		);
		expect(draftButton).not.toContain("variant=");
	});

	it("缺 products.publish 時補一句說明，而不是靜默少一顆按鈕", () => {
		expect(rendered).toMatch(/\{canPublish \? null : \(/);
		expect(rendered).toContain("本次工作階段沒有「商品上架」授權");
	});

	it("不得改回 disabled（推翻 L3857 的裁決）", () => {
		expect(rendered).not.toContain("disabled={!canPublish}");
		expect(rendered).not.toContain("disabled={delegated && !canPublish}");
	});
});
