import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import { fileURLToPath } from "node:url";
import { expect, test } from "vitest";

const ROOT = fileURLToPath(new URL("../..", import.meta.url));

const SHARED_DIRS = ["features/seller-center", "features/seller"] as const;

const DELEGATED_IMPORT =
	/(?:from\s+|import\s*\(?\s*)["'](?:@\/features\/delegated-operations(?:\/[^"']*)?|@\/lib\/seller-data\/delegated-repos|@\/lib\/api\/delegated(?:-runtime)?|(?:\.\.?\/)+delegated-operations(?:\/[^"']*)?)["']/;

const DELEGATED_MODE_READ = /\.mode\s*[!=]==\s*["']delegated["']/;

const DELEGATED_COMMANDS = /\bdelegatedCommands\b/;

const KNOWN_IMPORTERS: Readonly<Record<string, string>> = {
	"features/seller-center/products/ProductsPage.tsx": "B4-6b2d",
	"features/seller-center/posts/PostComposeClient.tsx": "B4-6b2f",
};

const KNOWN_MODE_READERS: Readonly<Record<string, string>> = {
	"features/seller-center/products/ProductsPage.tsx": "B4-6b2d",
	"features/seller-center/posts/PostComposeClient.tsx": "B4-6b2f",
	"features/seller-center/posts/SellerPostsClient.tsx": "B4-6b2f",
	"features/seller-center/profile/SellerProfileClient.tsx": "later",
	"features/seller/components/SellerProfileBranding.tsx": "later",
};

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

function filesMatching(pattern: RegExp): string[] {
	return sharedFiles().filter((f) =>
		pattern.test(readFileSync(join(ROOT, f), "utf8")),
	);
}

test("共用賣家頁不 import 代行專用程式（已知例外只減不增）", () => {
	const offenders = filesMatching(DELEGATED_IMPORT).filter(
		(f) => !(f in KNOWN_IMPORTERS),
	);
	expect(offenders).toEqual([]);
	for (const known of Object.keys(KNOWN_IMPORTERS)) {
		expect(DELEGATED_IMPORT.test(readFileSync(join(ROOT, known), "utf8"))).toBe(
			true,
		);
	}
});

test("共用賣家頁不讀代行模式（已知例外只減不增）", () => {
	const offenders = filesMatching(DELEGATED_MODE_READ).filter(
		(f) => !(f in KNOWN_MODE_READERS),
	);
	expect(offenders).toEqual([]);
	for (const known of Object.keys(KNOWN_MODE_READERS)) {
		expect(
			DELEGATED_MODE_READ.test(readFileSync(join(ROOT, known), "utf8")),
		).toBe(true);
	}
});

test("共用賣家頁不用 delegatedCommands（已知例外只減不增）", () => {
	const offenders = filesMatching(DELEGATED_COMMANDS).filter(
		(f) => !(f in KNOWN_IMPORTERS),
	);
	expect(offenders).toEqual([]);
});

test("守門 regex 自我檢查", () => {
	expect(
		DELEGATED_IMPORT.test(
			'import { x } from "@/features/delegated-operations/state/session";',
		),
	).toBe(true);
	expect(
		DELEGATED_IMPORT.test(
			'import { createDelegatedRepos } from "@/lib/seller-data/delegated-repos";',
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
	expect(DELEGATED_MODE_READ.test('if (scope.mode === "delegated") {')).toBe(
		true,
	);
	expect(DELEGATED_MODE_READ.test('if (scope.mode === "seller") {')).toBe(
		false,
	);
});
