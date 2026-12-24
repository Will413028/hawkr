import assert from "node:assert/strict";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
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

const themedCss = [
	":root { --brand-rgb: 184 68 31; --forest: #334c0f; --action: var(--forest); --space: .25rem; --radius: 14px;",
	"--subtle: rgb(var(--brand-rgb) / 0.1); --white: #fff; --hover: #8f3315; --mix: #f2a541; }",
	'[data-theme="dark"] { --brand-rgb: 242 165 65; --forest: #f2a541;',
	"--hover: color-mix(in srgb, var(--mix) 82%, var(--white)); }",
].join(" ");

function role(light, dark, lightHighContrast, darkHighContrast) {
	const binding = ([key, value]) => ({ source: "web", key, value });
	return {
		light: binding(light),
		dark: binding(dark),
		lightHighContrast: binding(lightHighContrast),
		darkHighContrast: binding(darkHighContrast),
	};
}

function themed(t) {
	const f = fixture(t);
	f.web(themedCss);
	f.contract.app = {
		colors: [
			{
				id: "brand",
				...role(
					["--action", "#334c0f"],
					["--action", "#f2a541"],
					["--hover", "#8f3315"],
					["--hover", "#f4b563"],
				),
			},
			{
				id: "brandSubtle",
				...role(
					["--subtle", "#b8441f1a"],
					["--subtle", "#f2a5411a"],
					["--subtle", "#b8441f1a"],
					["--subtle", "#f2a5411a"],
				),
			},
		],
		spacing: ["space.xs"],
		radius: [],
	};
	return f;
}

function failuresOf(f) {
	return f.check().failures.join("\n");
}

test("checks app color roles against the light and dark themes", (t) => {
	const result = themed(t).check();
	assert.deepEqual(result.failures, []);
	assert.equal(result.appChecks, 8);
});

for (const variant of [
	"light",
	"dark",
	"lightHighContrast",
	"darkHighContrast",
]) {
	test(`fails a changed ${variant} contract value`, (t) => {
		const f = themed(t);
		f.contract.app.colors[0][variant].value = "#000000";
		assert.match(failuresOf(f), new RegExp(`brand\\.${variant}.*#000000`));
	});
}

test("fails a changed dark CSS value", (t) => {
	const f = themed(t);
	f.web(themedCss.replace("--forest: #f2a541", "--forest: #ffffff"));
	assert.match(failuresOf(f), /brand\.dark .*#ffffff/);
	assert.doesNotMatch(failuresOf(f), /brand\.light /);
});

test("fails color syntax it does not understand", (t) => {
	for (const syntax of [
		"oklch(0.5 0.1 30)",
		"rgba(1, 2, 3, 0.5)",
		"color-mix(in oklab, #ffffff 50%, #000000)",
		"color-mix(in srgb, #ffffff, #000000)",
		"rgb(300 0 0 / 0.5)",
		"rgb(1 2 3 / 2)",
	]) {
		const f = themed(t);
		f.web(themedCss.replace("--hover: #8f3315", `--hover: ${syntax}`));
		assert.match(failuresOf(f), /Unsupported color/, syntax);
	}
});

test("fails a canonical color that becomes translucent", (t) => {
	const f = themed(t);
	f.web(themedCss.replace("--forest: #334c0f", "--forest: rgb(1 2 3 / 0.5)"));
	assert.match(failuresOf(f), /brand\.action .*Unsupported opaque color/);
});

test("fails app references that are not dimension tokens", (t) => {
	const f = themed(t);
	f.contract.app.spacing = ["space.missing"];
	f.contract.app.radius = ["brand.action"];
	assert.match(failuresOf(f), /space\.missing/);
	assert.match(failuresOf(f), /brand\.action.*dimension/);
});

test("fails an app role without all four appearances", (t) => {
	const f = themed(t);
	delete f.contract.app.colors[0].darkHighContrast;
	assert.match(failuresOf(f), /brand\.darkHighContrast/);
});

const realContract = () =>
	JSON.parse(
		readFileSync(
			new URL("../design-system/cross-platform-tokens.json", import.meta.url),
			"utf8",
		),
	);

test("the repository contract fails when any appearance value changes", () => {
	assert.deepEqual(checkCrossPlatformTokens().failures, []);
	const roles = realContract().app.colors;
	assert.deepEqual(
		roles.map((entry) => entry.id),
		["brand", "onBrand", "brandSubtle", "secondaryText", "ratingStar"],
	);
	for (const [index] of roles.entries()) {
		for (const variant of [
			"light",
			"dark",
			"lightHighContrast",
			"darkHighContrast",
		]) {
			const contract = realContract();
			contract.app.colors[index][variant].value = "#010203";
			assert.equal(
				checkCrossPlatformTokens({ contract }).passed,
				false,
				`${roles[index].id}.${variant}`,
			);
		}
	}
});
