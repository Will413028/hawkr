import assert from "node:assert/strict";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { checkCrossPlatformTokens } from "../scripts/check-cross-platform-tokens.mjs";

function fixture(t) {
	const root = mkdtempSync(join(tmpdir(), "hawkr-token-gate-"));
	t.after(() => rmSync(root, { recursive: true, force: true }));
	const web = (content) => writeFileSync(join(root, "tokens.css"), content);
	web(
		":root { --forest: #334c0f; --action: var(--forest); --space: .25rem; } [data-theme='dark'] { --action: #ffffff; }",
	);
	const contract = {
		schemaVersion: 1,
		sources: { web: { platform: "web", path: "tokens.css", format: "css" } },
		tokens: [
			{
				id: "brand.action",
				type: "color",
				value: "#334c0f",
				bindings: [{ source: "web", key: "--action" }],
			},
			{
				id: "space.xs",
				type: "dimension",
				value: 4,
				bindings: [{ source: "web", key: "--space" }],
			},
		],
		exceptions: [],
	};
	return {
		root,
		web,
		contract,
		check: () => checkCrossPlatformTokens({ webRoot: root, contract }),
	};
}

test("checks the Web token declarations", (t) => {
	const result = fixture(t).check();
	assert.equal(result.passed, true);
	assert.equal(result.checked, 2);
});

test("resolves source aliases, normalizes rem, and excludes dark or route overrides", (t) => {
	const f = fixture(t);
	f.web(
		":root { --forest: #334c0f; --action: var(--forest); --space: .25rem; } [data-theme='dark'] { --action: #ffffff; } .seller { --action: #000000; } @media (max-width: 600px) { :root { --action: #ffffff; } }",
	);
	assert.equal(f.check().passed, true);
});

test("fails a changed Web color behind a semantic alias", (t) => {
	const f = fixture(t);
	f.web(
		":root { --forest: #719244; --action: var(--forest); --space: .25rem; }",
	);
	const result = f.check();
	assert.equal(result.passed, false);
	assert.ok(
		result.failures.some(
			(failure) =>
				failure.includes("web:--action") && failure.includes("#719244"),
		),
	);
});

test("rejects a source that is not Web CSS", (t) => {
	const f = fixture(t);
	f.contract.sources.app = {
		platform: "buyer",
		path: "tokens.dart",
		format: "dart",
	};
	f.contract.tokens[0].bindings.push({
		source: "app",
		key: "AppColors.action",
	});
	const result = f.check();
	assert.equal(result.passed, false);
	assert.ok(
		result.failures.some((failure) =>
			failure.includes("Unsupported source buyer/dart"),
		),
	);
});

test("fails missing and circular CSS aliases with actionable diagnostics", (t) => {
	const f = fixture(t);
	f.web(":root { --action: var(--missing); --space: .25rem; }");
	assert.ok(
		f
			.check()
			.failures.some((failure) =>
				failure.includes("Missing CSS alias --missing"),
			),
	);
	f.web(
		":root { --action: var(--forest); --forest: var(--action); --space: .25rem; }",
	);
	assert.ok(
		f
			.check()
			.failures.some((failure) => failure.includes("Circular CSS alias")),
	);
});

test("tracks known exceptions so stale divergence values also fail", (t) => {
	const f = fixture(t);
	f.contract.exceptions.push({
		id: "space.compact",
		type: "dimension",
		bindings: [{ source: "web", key: "--space", value: 4 }],
	});
	assert.equal(f.check().passed, true);
	f.contract.exceptions[0].bindings[0].value = 8;
	assert.ok(
		f
			.check()
			.failures.some((failure) =>
				failure.includes("review and update the tracked exception"),
			),
	);
});
