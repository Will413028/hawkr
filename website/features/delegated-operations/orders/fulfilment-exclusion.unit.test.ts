import { readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const ROOT = fileURLToPath(new URL("../../..", import.meta.url));
const DELEGATED_ORDER_DIRS = [
	"features/delegated-operations/orders",
	"app/(delegated)/adm/[storeId]/orders",
	"app/(delegated)/adm/api/orders",
];
const SELLER_ORDERS_HOOK = "lib/hooks/useOrders.ts";

function stripComments(source: string): string {
	return source
		.replace(/\/\*[\s\S]*?\*\//g, "")
		.split("\n")
		.filter((line) => !line.trimStart().startsWith("//"))
		.join("\n");
}

function walk(dir: string): string[] {
	const out: string[] = [];
	let entries: string[];
	try {
		entries = readdirSync(join(ROOT, dir));
	} catch {
		return out;
	}
	for (const entry of entries) {
		const rel = join(dir, entry);
		if (statSync(join(ROOT, rel)).isDirectory()) out.push(...walk(rel));
		else if (/\.tsx?$/.test(entry) && !entry.endsWith(".unit.test.ts")) {
			out.push(rel);
		}
	}
	return out;
}

function read(file: string): string {
	return stripComments(readFileSync(join(ROOT, file), "utf8"));
}

const delegatedFiles = DELEGATED_ORDER_DIRS.flatMap((dir) => walk(dir));

/** 出貨／履約與「代行下不掛」的資料層。命中任一個都代表禁區被接回來了。 */
const FORBIDDEN_IMPORT_TOKENS = [
	"lib/seller/shipment",
	"lib/after-sales",
	"useSellerDashboard",
	"useSellerWorkspaceRealtime",
	"useSellerAfterSales",
	"useSellerSelf",
	"useQueryIdentity",
	"lib/orders/repo",
];

/** 即時同步的訂閱者掛在賣家中心外框（代行用的是 `DelegatedWorkspaceFrame`，不會接回）。 */
const SELLER_SHELL = "features/seller-center/components/SellerCenterShell.tsx";

/** 畫面上的履約元素。`批次` 只出現在商品頁，訂單頁一顆都不准有。 */
const FORBIDDEN_MARKUP_TOKENS = [
	'type="checkbox"',
	"批次",
	"預約出貨",
	"呼叫黑貓取件",
	"下載託運單 PDF",
	"預約取號",
	"出貨確認",
];

describe("代行訂單面：履約禁區", () => {
	it("掃描範圍不是空的（否則底下每一條都會空過）", () => {
		expect(delegatedFiles.length).toBeGreaterThanOrEqual(6);
	});

	for (const token of FORBIDDEN_IMPORT_TOKENS) {
		it(`代行訂單面不 import ${token}`, () => {
			const offenders = delegatedFiles.filter((file) =>
				read(file).includes(token),
			);
			expect(offenders).toEqual([]);
		});
	}

	it("鑑別力：賣家中心外框本來就有 useSellerWorkspaceRealtime", () => {
		expect(read(SELLER_SHELL)).toContain("useSellerWorkspaceRealtime");
	});

	for (const token of FORBIDDEN_MARKUP_TOKENS) {
		it(`代行訂單面不渲染 ${token}`, () => {
			const offenders = delegatedFiles.filter((file) =>
				read(file).includes(token),
			);
			expect(offenders).toEqual([]);
		});
	}

	it("代行訂單面只有 GET：沒有任何寫入方法", () => {
		const offenders = delegatedFiles.filter((file) =>
			/method:\s*"(POST|PUT|PATCH|DELETE)"/.test(read(file)),
		);
		expect(offenders).toEqual([]);
	});

	it("鑑別力：同一個判定式在商品的 publish route 上會命中", () => {
		const publishRoute =
			"app/(delegated)/adm/api/products/[storeId]/[productId]/publish/route.ts";
		expect(/method:\s*"(POST|PUT|PATCH|DELETE)"/.test(read(publishRoute))).toBe(
			true,
		);
	});
});

describe("代行訂單面：快取鍵隔離（定案第 4 條）", () => {
	const FORBIDDEN_KEY_TOKENS = ["queryKeys.seller.", "queryKeys.buyer."];

	for (const token of FORBIDDEN_KEY_TOKENS) {
		it(`不使用 ${token}`, () => {
			const offenders = delegatedFiles.filter((file) =>
				read(file).includes(token),
			);
			expect(offenders).toEqual([]);
		});
	}

	it("鑑別力：賣家訂單 hook 本來就用登入身分的鍵", () => {
		const hook = read(SELLER_ORDERS_HOOK);
		expect(hook).toContain("queryKeys.buyer.");
		expect(hook).toContain("useQueryIdentity");
	});

	it("代行訂單面用的是 delegated 鍵家族", () => {
		const usesDelegatedKeys = delegatedFiles.some((file) =>
			read(file).includes("queryKeys.delegated."),
		);
		expect(usesDelegatedKeys).toBe(true);
	});
});
