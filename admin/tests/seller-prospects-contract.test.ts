import assert from "node:assert/strict";
import { readdir, readFile } from "node:fs/promises";
import path from "node:path";
import test from "node:test";

import { OutreachStatus } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/prospect_pb";
import { EDITABLE_OUTREACH_STATUSES } from "../src/lib/seller-prospects";

test("EDITABLE_OUTREACH_STATUSES 不含 CONVERTED（不可由 admin 設定）", () => {
	assert.equal(
		EDITABLE_OUTREACH_STATUSES.includes(OutreachStatus.CONVERTED),
		false,
	);
});

const SELLER_PROSPECTS_ROOT = "src/app/admin/seller-prospects";
const DELEGATED_OPERATIONS_CSS_PATH =
	"src/styles/pages/DelegatedOperations.css";
const DELEGATED_OPERATIONS_CSS_IMPORT =
	"@/styles/pages/DelegatedOperations.css";

function extractAdmClassNames(css: string): Set<string> {
	const names = new Set<string>();
	for (const match of css.matchAll(/\.(adm-[a-zA-Z0-9-]+)/gu)) {
		const name = match[1];
		if (!name.endsWith("-")) names.add(name);
	}
	return names;
}

async function collectTsxFiles(dir: string): Promise<string[]> {
	const entries = await readdir(dir, { withFileTypes: true });
	const files: string[] = [];
	for (const entry of entries) {
		const full = path.join(dir, entry.name);
		if (entry.isDirectory()) {
			files.push(...(await collectTsxFiles(full)));
		} else if (entry.isFile() && entry.name.endsWith(".tsx")) {
			files.push(full);
		}
	}
	return files;
}

test("seller-prospects 底下用到治理樣式的檔案都要 import DelegatedOperations.css", async () => {
	const css = await readFile(DELEGATED_OPERATIONS_CSS_PATH, "utf8");
	const admClassNames = [...extractAdmClassNames(css)];
	assert.ok(
		admClassNames.length > 0,
		"沒抽到任何 adm-* class——正則可能壞了，這則測試會變成永遠綠燈的假保護",
	);

	const files = await collectTsxFiles(SELLER_PROSPECTS_ROOT);
	const missing: string[] = [];
	for (const file of files) {
		const source = await readFile(file, "utf8");
		const usesComponent = /<GovernanceNoticeBanner\b/u.test(source);
		const usesAdmClass = admClassNames.some((name) => source.includes(name));
		if (
			(usesComponent || usesAdmClass) &&
			!source.includes(DELEGATED_OPERATIONS_CSS_IMPORT)
		) {
			missing.push(file);
		}
	}
	assert.deepEqual(
		missing,
		[],
		`用到 GovernanceNoticeBanner 或 DelegatedOperations.css 定義的 adm-* class 卻沒 import 它: ${missing.join(", ")}`,
	);
});
