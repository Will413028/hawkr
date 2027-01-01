import assert from "node:assert/strict";
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

const ROOT = fileURLToPath(new URL("..", import.meta.url));

const DELEGATED_ONLY = [
	"app/(delegated)",
	"features/delegated-operations",
] as const;

const DELEGATED_SCOPE_TOKENS =
	/useSellerDataScope|useDelegatedSession|useOptionalDelegatedSession|useStorefrontRepo|usePostRepo|useMediaUploadRepo|useShippingProfileRepo|useProductRepo/;

const PUBLIC_ROUTE_GROUPS = [
	"(public)",
	"(commerce)",
	"(content)",
	"(account)",
	"(auth)",
] as const;

const NAV_SINK =
	/(?:href\s*=|router\.(?:push|replace)\(|\bredirect\(|window\.open\(|location\.href\s*=)/g;

function walk(dir: string): string[] {
	const out: string[] = [];
	let entries: string[];
	try {
		entries = readdirSync(join(ROOT, dir));
	} catch {
		return out;
	}
	for (const entry of entries) {
		if (entry === "node_modules" || entry === ".next" || entry === ".git") {
			continue;
		}
		const rel = relative(ROOT, join(ROOT, dir, entry));
		if (statSync(join(ROOT, rel)).isDirectory()) out.push(...walk(rel));
		else if (/\.(ts|tsx)$/.test(rel)) out.push(rel);
	}
	return out;
}

function isDelegatedOnly(path: string): boolean {
	return DELEGATED_ONLY.some((dir) => path.startsWith(`${dir}/`));
}

function publicRouteRoots(): Set<string> {
	const roots = new Set<string>();
	for (const group of PUBLIC_ROUTE_GROUPS) {
		for (const entry of readdirSync(join(ROOT, "app", "[locale]", group), {
			withFileTypes: true,
		})) {
			if (!entry.isDirectory()) continue;
			if (/^[@(_[]/.test(entry.name)) continue;
			roots.add(`/${entry.name}`);
		}
	}
	return roots;
}

function delegatedScopeFiles(): string[] {
	return ["app", "features", "lib", "components"]
		.flatMap(walk)
		.filter((path) => !/\.(test|spec|unit\.test)\.tsx?$/.test(path))
		.filter(
			(path) =>
				isDelegatedOnly(path) ||
				DELEGATED_SCOPE_TOKENS.test(readFileSync(join(ROOT, path), "utf8")),
		);
}

interface NavHit {
	file: string;
	line: number;
	target: string;
}

function publicNavHits(file: string, roots: ReadonlySet<string>): NavHit[] {
	const text = readFileSync(join(ROOT, file), "utf8");
	const hits: NavHit[] = [];
	for (const match of text.matchAll(NAV_SINK)) {
		const index = match.index ?? 0;
		const literal = text.slice(index, index + 200).match(/["'`]([^"'`\n]*)/);
		if (!literal) continue;
		const target = literal[1];
		if (!target.startsWith("/")) continue;
		const segment = `/${target.slice(1).split(/[/?#]/)[0]}`;
		if (!roots.has(segment)) continue;
		hits.push({
			file,
			line: text.slice(0, index).split("\n").length,
			target,
		});
	}
	return hits;
}

test("代行 scope 之下沒有通往買家公開面的字面值導航", () => {
	const roots = publicRouteRoots();
	assert.ok(
		roots.has("/products") && roots.has("/cart") && roots.size >= 10,
		`公開路由禁區推導失敗（${roots.size} 條），這條斷言已失去鑑別力`,
	);

	const offenders = delegatedScopeFiles().flatMap((file) =>
		publicNavHits(file, roots),
	);
	assert.deepEqual(
		offenders.map((hit) => `${hit.file}:${hit.line} → ${hit.target}`),
		[],
		"代行工作區導向買家公開面：草稿在那裡是 404，已上架的則把代行工作階段的上下文丟掉。要看買家視角請用工作區內的自繪預覽（/adm/{storeId}/products/{productId}/preview）。",
	);
});

test("代行專屬檔案不得直接呼叫公開（匿名）transport", () => {
	const offenders = delegatedScopeFiles()
		.filter(isDelegatedOnly)
		.filter((file) =>
			/\bpublicTransport\b|PublicClient\(/.test(
				readFileSync(join(ROOT, file), "utf8"),
			),
		);
	assert.deepEqual(
		offenders,
		[],
		"代行工作區的資料一律走 /adm/api/* BFF：公開端點只看得到 publish_status=4402，草稿在那裡查不到，而失敗形狀是靜默空白不是報錯。",
	);
});

test("代行 scope 的檔案集合非空，且涵蓋 scope.mode 雙寫的那支檔案", () => {
	const files = delegatedScopeFiles();
	assert.ok(files.length > 20, `代行 scope 只掃到 ${files.length} 支檔案`);
	assert.ok(
		files.includes("features/seller-center/products/ProductsPage.tsx"),
		"商品列表是賣家中心與代行工作區雙寫的同一支元件，唯一的破口就出在它身上 —— 掃不到它，這支 gate 對真實破口失明",
	);
	assert.ok(
		files.some((f) => f.startsWith("app/(delegated)/")),
		"代行專屬目錄一支都沒掃到",
	);
});
