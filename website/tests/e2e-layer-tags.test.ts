import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { hermeticEnv } from "./helpers/hermetic-env";

const repoRoot = fileURLToPath(new URL("../", import.meta.url));

const INTENT_TAGS = ["ui", "contract"];

interface ListedSpec {
	title: string;
	file: string;
	line: number;
	tags?: string[];
}

interface ListedSuite {
	file?: string;
	specs?: ListedSpec[];
	suites?: ListedSuite[];
}

function collectSpecs(suite: ListedSuite, file?: string): ListedSpec[] {
	const own = suite.file ?? file;
	const specs = (suite.specs ?? []).map((spec) => ({
		...spec,
		file: spec.file ?? own ?? "(unknown)",
	}));
	for (const child of suite.suites ?? []) {
		specs.push(...collectSpecs(child, own));
	}
	return specs;
}

function listMainConfigSpecs(): ListedSpec[] {
	const stdout = execFileSync(
		"node",
		[
			"node_modules/@playwright/test/cli.js",
			"test",
			"--list",
			"--reporter=json",
		],
		{
			cwd: repoRoot,
			encoding: "utf8",
			env: hermeticEnv(),
			maxBuffer: 64 * 1024 * 1024,
		},
	);
	const report = JSON.parse(stdout) as { suites: ListedSuite[] };
	return report.suites.flatMap((suite) => collectSpecs(suite));
}

test("every Playwright test declares exactly one layer intent tag", () => {
	const specs = listMainConfigSpecs();
	assert.ok(specs.length > 0, "playwright --list returned no tests");

	const offenders = specs
		.map((spec) => ({
			spec,
			intents: (spec.tags ?? []).filter((tag) => INTENT_TAGS.includes(tag)),
		}))
		.filter(({ intents }) => intents.length !== 1)
		.map(
			({ spec, intents }) =>
				`${spec.file}:${spec.line} › ${spec.title} → [${intents.join(", ") || "none"}]`,
		);

	assert.deepEqual(
		[...new Set(offenders)],
		[],
		"每個 e2e test 必須帶且只帶一個意圖標籤（@ui 或 @contract），另可選擇性加 @live。\n" +
			"沒有標籤的測試 = 沒有人決定它該在哪個 CI 階梯上跑（這正是硬編碼檔案清單的失效模式）。\n" +
			offenders.join("\n"),
	);
});

test("the hermetic and live layers partition the whole suite", () => {
	const specs = listMainConfigSpecs();
	const live = specs.filter((spec) => (spec.tags ?? []).includes("live"));
	const hermetic = specs.filter((spec) => !(spec.tags ?? []).includes("live"));

	assert.equal(
		live.length + hermetic.length,
		specs.length,
		"@live / hermetic must be a partition — `--grep @live` plus `--grep-invert @live` has to cover every test exactly once",
	);
	assert.ok(
		live.length > 0 && hermetic.length > 0,
		`both layers must be non-empty (live=${live.length}, hermetic=${hermetic.length}); ` +
			"an empty layer means a CI step is silently running nothing",
	);
});
