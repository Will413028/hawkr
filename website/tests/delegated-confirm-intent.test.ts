import assert from "node:assert/strict";
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

const ROOT = fileURLToPath(new URL("..", import.meta.url));

const CONFIRM_CALL = /confirmMutation\(/;

const INTENT_LITERAL = /^[ \t]*intent:\s*(["'`])/gm;

const INTENT_DECLARED = /^[ \t]*intent:(?!\s*string\b)/gm;

const NAMES_TARGET_STORE = /\$\{[^}]*targetStore/;

interface IntentHit {
	file: string;
	line: number;
	text: string;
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
		if (entry === "node_modules" || entry === ".next" || entry === ".git") {
			continue;
		}
		const rel = relative(ROOT, join(ROOT, dir, entry));
		if (statSync(join(ROOT, rel)).isDirectory()) out.push(...walk(rel));
		else if (/\.tsx?$/.test(rel)) out.push(rel);
	}
	return out;
}

function confirmFiles(): string[] {
	return ["app", "components", "features", "lib"]
		.flatMap(walk)
		.filter((path) => !/\.(test|spec|unit\.test)\.tsx?$/.test(path))
		.filter((path) =>
			CONFIRM_CALL.test(readFileSync(join(ROOT, path), "utf8")),
		);
}

function intentLiterals(file: string, src: string): IntentHit[] {
	const hits: IntentHit[] = [];
	INTENT_LITERAL.lastIndex = 0;
	let match = INTENT_LITERAL.exec(src);
	while (match) {
		const quote = match[1];
		const start = match.index + match[0].length;
		let cursor = start;
		while (cursor < src.length) {
			if (src[cursor] === "\\") {
				cursor += 2;
				continue;
			}
			if (src[cursor] === quote) break;
			cursor += 1;
		}
		hits.push({
			file,
			line: src.slice(0, match.index).split("\n").length,
			text: src.slice(start, cursor),
		});
		INTENT_LITERAL.lastIndex = cursor + 1;
		match = INTENT_LITERAL.exec(src);
	}
	return hits;
}

function allIntents(): IntentHit[] {
	return confirmFiles().flatMap((file) =>
		intentLiterals(file, readFileSync(join(ROOT, file), "utf8")),
	);
}

test("確認抽屜的 intent 不得寫「本店」", () => {
	const offenders = allIntents()
		.filter((hit) => hit.text.includes("本店"))
		.map((hit) => `${hit.file}:${hit.line}`);

	assert.deepEqual(
		offenders,
		[],
		"代行是替別人操作：「本店」既沒指出是哪一家、讀起來還像管理員自己的店，而抽屜是按錯店的最後一道關卡。改用 features/delegated-operations/confirm-content.ts 的 targetStoreLabel（拿不到店名退『店家 {id}』）。",
	);
});

test("確認抽屜的 intent 必須用 targetStoreLabel 指名店家", () => {
	const offenders = allIntents()
		.filter((hit) => !NAMES_TARGET_STORE.test(hit.text))
		.map((hit) => `${hit.file}:${hit.line}`);

	assert.deepEqual(
		offenders,
		[],
		"每一則 intent 都要指名目標店家，且稱呼一律由 targetStoreLabel 產生（直接呼叫或元件頂部算出來的 targetStore），不要各自組字串。",
	);
});

test("intent 一律寫成行內字面值，掃描器才讀得到", () => {
	for (const file of confirmFiles()) {
		const src = readFileSync(join(ROOT, file), "utf8");
		const declared = src.match(INTENT_DECLARED)?.length ?? 0;
		const literals = intentLiterals(file, src).length;
		assert.equal(
			literals,
			declared,
			`${file}：有 ${declared} 個 intent，但只讀得到 ${literals} 個字面值。intent 若改由函式或變數組出來，上面兩條規則就對它失明 —— 要這麼寫請同時擴充本檔的述詞。`,
		);
	}
});

test("intent 的掃描集合涵蓋六支組確認文案的檔案（鑑別力自檢）", () => {
	const files = confirmFiles();
	const intents = allIntents();

	assert.ok(
		intents.length >= 8,
		`只掃到 ${intents.length} 則 intent，述詞有誤`,
	);
	for (const expected of [
		"features/delegated-operations/products/DelegatedProductCreatePage.tsx",
		"features/delegated-operations/products/DelegatedProductEditPage.tsx",
		"features/seller-center/products/ProductsPage.tsx",
		"features/seller-center/posts/PostComposeClient.tsx",
		"features/seller-center/profile/SellerProfileClient.tsx",
		"features/seller/components/SellerProfileBranding.tsx",
	]) {
		assert.ok(files.includes(expected), `掃描集合缺少 ${expected}`);
	}

	const bad = intentLiterals(
		"fake.tsx",
		`\t\t\tintent: \`以 ADM 身分替本店下架 \${n} 項商品\`,\n`,
	);
	assert.equal(bad.length, 1);
	assert.ok(bad[0].text.includes("本店"));
	assert.ok(!NAMES_TARGET_STORE.test(bad[0].text));

	const good = intentLiterals(
		"fake.tsx",
		`\t\t\tintent: \`以 ADM 身分替「\${targetStore}」下架 \${n} 項商品\`,\n`,
	);
	assert.equal(good.length, 1);
	assert.ok(!good[0].text.includes("本店"));
	assert.ok(NAMES_TARGET_STORE.test(good[0].text));
});
