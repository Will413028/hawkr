import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import { fileURLToPath } from "node:url";
import { expect, test } from "vitest";

const ROOT = fileURLToPath(new URL("../..", import.meta.url));

const SHARED_DIRS = [
	"features/seller-center",
	"features/seller",
	"features/product-editor",
	"lib/hooks",
] as const;

const ACTING_NOTICE_DIALOGS = [
	"features/seller-center/orders/AfterSaleDialogs.tsx",
	"features/seller-center/orders/CancelSellerOrderDialog.tsx",
];

const DELEGATED_IMPORT =
	/(?:from\s+|import\s*\(?\s*)["'](?:@\/features\/delegated-operations(?:\/[^"']*)?|@\/lib\/api\/delegated(?:-runtime)?|(?:\.\.?\/)+delegated-operations(?:\/[^"']*)?)["']/;

const DELEGATION_DECISIONS = [
	/\bdelegationSessionId\b/,
	/\bworkspaceBase\s*(?:[!=]==?|\?\?|\|\||&&|\?(?![.:]))/,
	/![\w.]*\bworkspaceBase\b/,
	/\bworkspaceBase\s*(?:\?\.|\.)\s*(?:startsWith|includes|endsWith|length)\b/,
	/\bownerStoreId\s*[!=]==?\s*null\b/,
	/\bnull\s*[!=]==?\s*[\w.]*\bownerStoreId\b/,
	/\.mode\s*[!=]==?/,
	/\bscope\.mode\b/,
	/\{[^}]*\bmode\b[^}]*\}\s*=\s*useSellerDataScope/,
];

const DELEGATED_COMMANDS = /\bdelegatedCommands\b/;

function walk(dir: string): string[] {
	const out: string[] = [];
	let entries: string[];
	try {
		entries = readdirSync(join(ROOT, dir));
	} catch {
		return out;
	}
	for (const entry of entries) {
		const rel = relative(ROOT, join(ROOT, dir, entry));
		if (statSync(join(ROOT, rel)).isDirectory()) out.push(...walk(rel));
		else if (/\.(ts|tsx)$/.test(rel) && !/\.(unit\.)?test\.tsx?$/.test(rel)) {
			out.push(rel);
		}
	}
	return out;
}

function sharedFiles(): string[] {
	return SHARED_DIRS.flatMap((d) => walk(d));
}

function filesMatching(...patterns: RegExp[]): string[] {
	return sharedFiles().filter((f) => {
		const source = readFileSync(join(ROOT, f), "utf8");
		return patterns.some((pattern) => pattern.test(source));
	});
}

const decidesByDelegation = (source: string) =>
	DELEGATION_DECISIONS.some((pattern) => pattern.test(source));

test("共用賣家頁不 import 代行專用程式", () => {
	expect(filesMatching(DELEGATED_IMPORT)).toEqual([]);
});

test("共用賣家頁與共用 hook 不以工作階段 ID、工作區路徑或 mode 判斷代行", () => {
	expect(filesMatching(...DELEGATION_DECISIONS)).toEqual([]);
});

test("代行說明只由取消與退款的確認視窗讀取", () => {
	expect(filesMatching(/\bactingNotice\b/).sort()).toEqual(
		ACTING_NOTICE_DIALOGS,
	);
});

test("共用賣家頁不用 delegatedCommands", () => {
	expect(filesMatching(DELEGATED_COMMANDS)).toEqual([]);
});

test("守門 regex 自我檢查", () => {
	expect(
		DELEGATED_IMPORT.test(
			'import { x } from "@/features/delegated-operations/state/session";',
		),
	).toBe(true);
	expect(
		DELEGATED_IMPORT.test(
			'import { delegatedTransportOf } from "@/lib/api/delegated";',
		),
	).toBe(true);
	expect(
		DELEGATED_IMPORT.test('import type { M } from "@/lib/api/delegated";'),
	).toBe(true);
	expect(
		DELEGATED_IMPORT.test('import "@/features/delegated-operations/labels";'),
	).toBe(true);
	expect(DELEGATED_IMPORT.test('import { x } from "@/lib/api/client";')).toBe(
		false,
	);
	for (const source of [
		"const delegated = scope.delegationSessionId !== null;",
		'if (scope.mode === "delegated") {',
		'enabled: scope.mode === "seller" && hasSeller,',
		"const { mode } = useSellerDataScope();",
		"linkProducts={scope.workspaceBase === null}",
		'href={`${scope.workspaceBase ?? "/seller-center"}/orders`}',
		"scope.workspaceBase ? a : b",
		"if (!scope.workspaceBase) return;",
		'scope.workspaceBase.startsWith("/adm")',
		'scope.workspaceBase?.includes("/adm/")',
		'scope.workspaceBase.endsWith("seller-center")',
		"scope.workspaceBase.length > 14",
		"const delegated = scope.ownerStoreId !== null;",
		"if (scope.ownerStoreId == null) return;",
		"null === scope.ownerStoreId",
	]) {
		expect(decidesByDelegation(source), source).toBe(true);
	}
	for (const source of [
		'scope.hasCapability("orders.after_sales")',
		"href={`${scope.workspaceBase}/orders`}",
		"() => productRoutes(scope.workspaceBase),",
		"const sellerId = scope.ownerStoreId ?? storeIdOf(seller);",
	]) {
		expect(decidesByDelegation(source), source).toBe(false);
	}
});
