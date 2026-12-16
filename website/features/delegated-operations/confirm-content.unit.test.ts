import { readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { targetStoreLabel } from "./confirm-content";

const ROOT = fileURLToPath(new URL("../..", import.meta.url));
const POST_COMPOSE = "features/seller-center/posts/PostComposeClient.tsx";

function read(file: string): string {
	return readFileSync(join(ROOT, file), "utf8");
}

describe("targetStoreLabel", () => {
	it("有店名就用店名", () => {
		expect(targetStoreLabel("梨山盛花園", "2685914682")).toBe("梨山盛花園");
	});

	it("空白店名不算有店名", () => {
		expect(targetStoreLabel("   ", "2685914682")).toBe("店家 2685914682");
	});

	it("拿不到店名時退店家編號，而不是「本店」", () => {
		const label = targetStoreLabel(null, "2685914682");
		expect(label).toBe("店家 2685914682");
		expect(label).not.toContain("本店");
	});

	it("兩者都沒有時明說無法確認，不給一句讀得通的空話", () => {
		const label = targetStoreLabel(undefined, "");
		expect(label).toContain("無法確認");
		expect(label).not.toContain("本店");
	});
});

describe("貼文代發：署名列", () => {
	const source = read(POST_COMPOSE);

	it("代行分支不再以店名的有無決定整行的存在", () => {
		expect(source).toMatch(
			/以「\$\{targetStoreLabel\(sellerName, scope\.ownerStoreId\)\}」名義，由 ADM 代行發布/,
		);
	});

	it("賣家自己那條分支原樣保留（/seller-center 行為不變）", () => {
		expect(source).toMatch(/以「\$\{sellerName\}」名義發布/);
	});
});
